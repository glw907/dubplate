package subsonic

import (
	"context"
	"errors"
	"slices"
	"strconv"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/stars"
)

// starsEndpoints answers a member's stars and ratings. The stars
// service keeps each member's rows apart; these methods check that the
// member can see every item a request names, and filter every list
// through the catalog's reads under the member's viewer.
var starsEndpoints = map[string]handler{
	"star":        star,
	"unstar":      unstar,
	"setRating":   setRating,
	"getStarred":  getStarred,
	"getStarred2": getStarred2,
}

func (c *call) stars() *stars.Service {
	return stars.New(stars.Config{Store: c.s.cfg.Store, Now: c.s.cfg.Now})
}

func star(c *call)   { c.writeStars(c.stars().Star) }
func unstar(c *call) { c.writeStars(c.stars().Unstar) }

// writeStars applies write to the items c's id, albumId, and artistId
// values name. A request that names none is answered as error 10, and
// one naming an item the caller cannot see as error 70, before any
// write, so no batch is taken in part.
func (c *call) writeStars(write func(context.Context, identity.UserID, []stars.Item) error) {
	bare, ok := parseIDs(c, c.query["id"])
	if !ok {
		return
	}
	asAlbum, ok := parseIDs(c, c.query["albumId"])
	if !ok {
		return
	}
	asArtist, ok := parseIDs(c, c.query["artistId"])
	if !ok {
		return
	}
	if len(bare)+len(asAlbum)+len(asArtist) == 0 {
		c.missing("id")
		return
	}
	items, ok := c.visibleItems(bare, asAlbum, asArtist)
	if !ok {
		return
	}
	if err := write(c.r.Context(), c.member.User, items); err != nil {
		c.starsFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// setRating sets the caller's rating of the song, album, or artist id
// names: 1 to 5, or 0 to clear it.
func setRating(c *call) {
	raw := c.query.Get("id")
	if raw == "" {
		c.missing("id")
		return
	}
	text := c.query.Get("rating")
	if text == "" {
		c.missing("rating")
		return
	}
	// The range is checked here too, so a refused rating is answered
	// before the id is looked up.
	rating, err := strconv.Atoi(text)
	if err != nil || rating < 0 || rating > 5 {
		c.invalid("rating")
		return
	}
	bare, ok := parseIDs(c, []string{raw})
	if !ok {
		return
	}
	items, ok := c.visibleItems(bare, nil, nil)
	if !ok {
		return
	}
	if err := c.stars().Rate(c.r.Context(), c.member.User, items[0], rating); err != nil {
		c.starsFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// parseIDs parses raw as ids, skipping an empty one and answering a
// malformed one as error 70.
func parseIDs(c *call, raw []string) ([]id.ID, bool) {
	var out []id.ID
	for _, r := range raw {
		if r == "" {
			continue
		}
		v, err := id.Parse(r)
		if err != nil {
			notFound(c)
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
}

// visibleItems resolves bare, each a song, an album, or an artist,
// asAlbum, and asArtist to items the caller can see, each item once. An
// id that is unknown, hidden from the caller, or of another kind than
// its parameter names is answered as error 70, as browse answers one,
// and visibleItems reports false.
func (c *call) visibleItems(bare, asAlbum, asArtist []id.ID) ([]stars.Item, bool) {
	ctx, h, v := c.r.Context(), c.s.cfg.Store, c.viewer()
	songs, err := catalog.SongsByID(ctx, h, v, bare)
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	songIDs := idsOf(songs, func(s catalog.SongView) id.ID { return s.ID })
	bare = without(bare, songIDs)
	albums, err := catalog.AlbumsByID(ctx, h, v, append(bare, asAlbum...))
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	albumIDs := idsOf(albums, func(a catalog.AlbumView) id.ID { return a.ID })
	bare, asAlbum = without(bare, albumIDs), without(asAlbum, albumIDs)
	artists, err := catalog.ArtistsByID(ctx, h, v, append(bare, asArtist...))
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	artistIDs := idsOf(artists, func(a catalog.Artist) id.ID { return a.ID })
	bare, asArtist = without(bare, artistIDs), without(asArtist, artistIDs)
	if len(bare)+len(asAlbum)+len(asArtist) > 0 {
		notFound(c)
		return nil, false
	}
	var items []stars.Item
	named := map[stars.Item]bool{}
	for _, group := range []struct {
		kind stars.Kind
		ids  []id.ID
	}{{stars.Song, songIDs}, {stars.Album, albumIDs}, {stars.Artist, artistIDs}} {
		for _, v := range group.ids {
			if it := (stars.Item{Kind: group.kind, ID: v}); !named[it] {
				named[it] = true
				items = append(items, it)
			}
		}
	}
	return items, true
}

// without is the ids of list that found does not hold.
func without(list, found []id.ID) []id.ID {
	held := make(map[id.ID]bool, len(found))
	for _, v := range found {
		held[v] = true
	}
	var out []id.ID
	for _, v := range list {
		if !held[v] {
			out = append(out, v)
		}
	}
	return out
}

func idsOf[T any](list []T, key func(T) id.ID) []id.ID {
	out := make([]id.ID, len(list))
	for i, v := range list {
		out[i] = key(v)
	}
	return out
}

// keep is the entries of list whose key in holds, in order.
func keep[T any](list []T, key func(T) id.ID, in map[id.ID]bool) []T {
	var out []T
	for _, v := range list {
		if in[key(v)] {
			out = append(out, v)
		}
	}
	return out
}

// starsFailed answers err from the stars service, logged, as error 0.
func (c *call) starsFailed(err error) {
	if errors.Is(err, stars.ErrRating) {
		c.invalid("rating")
		return
	}
	c.s.cfg.Logger.Error("subsonic: keep a star or a rating", "method", c.method, "error", err)
	c.fail(opensubsonic.CodeGeneric, "The server could not keep the star or the rating.")
}

// memberStars fills the starred and userRating of a's items from the
// member's own stars and ratings. An artist carries a star and no
// rating on the wire.
func memberStars(c *call, a *annotation) error {
	var items []stars.Item
	for _, f := range a.songItems {
		items = append(items, stars.Item{Kind: stars.Song, ID: f.item})
	}
	for _, f := range a.albumItems {
		items = append(items, stars.Item{Kind: stars.Album, ID: f.item})
	}
	for _, f := range a.artistItems {
		items = append(items, stars.Item{Kind: stars.Artist, ID: f.item})
	}
	if len(items) == 0 {
		return nil
	}
	marks, err := c.stars().Marks(c.r.Context(), c.member.User, items)
	if err != nil {
		return err
	}
	starredAt := func(m stars.Mark) string {
		if m.Starred.IsZero() {
			return ""
		}
		return wireTime(m.Starred)
	}
	for kind, fields := range map[stars.Kind][]*memberFields{stars.Song: a.songItems, stars.Album: a.albumItems} {
		for _, f := range fields {
			m := marks[stars.Item{Kind: kind, ID: f.item}]
			f.Starred, f.UserRating = starredAt(m), m.Rating
		}
	}
	for _, f := range a.artistItems {
		f.Starred = starredAt(marks[stars.Item{Kind: stars.Artist, ID: f.item}])
	}
	return nil
}

// starsAlbumList answers getAlbumList's starred type, the member's
// starred albums newest first, or highest, the albums they rated,
// highest first, as the page q's folder, size, and offset name.
func starsAlbumList(c *call, kind string, q catalog.AlbumQuery) ([]catalog.AlbumView, error) {
	svc, ctx := c.stars(), c.r.Context()
	list := svc.Starred
	if kind == "highest" {
		list = svc.Rated
	}
	ids, err := list(ctx, c.member.User, stars.Album)
	if err != nil || len(ids) == 0 || q.Size == 0 {
		return nil, err
	}
	var in map[id.ID]bool
	if q.Folder != 0 {
		if in, err = c.folderAlbums(q.Folder); err != nil {
			return nil, err
		}
	}
	// The ids are resolved a chunk at a time, and the walk stops once
	// the page is full, so a small page never reads every album.
	var page []catalog.AlbumView
	skip := q.Offset
	for chunk := range slices.Chunk(ids, maxListSize) {
		albums, err := catalog.AlbumsByID(ctx, c.s.cfg.Store, c.viewer(), chunk)
		if err != nil {
			return nil, err
		}
		if in != nil {
			albums = keep(albums, albumKey, in)
		}
		if skip >= len(albums) {
			skip -= len(albums)
			continue
		}
		page = append(page, albums[skip:min(len(albums), skip+q.Size-len(page))]...)
		skip = 0
		if len(page) == q.Size {
			break
		}
	}
	return page, nil
}

func albumKey(a catalog.AlbumView) id.ID { return a.ID }

// folderAlbums is the set of albums in the music folder with wire id
// folder that the caller can see. The catalog's reads by id carry no
// folder, so the folder's albums are read page by page.
func (c *call) folderAlbums(folder int64) (map[id.ID]bool, error) {
	in := map[id.ID]bool{}
	for offset := 0; ; offset += maxListSize {
		page, err := catalog.AlbumList(c.r.Context(), c.s.cfg.Store, c.viewer(),
			catalog.AlbumQuery{Order: catalog.ByName, Folder: folder, Size: maxListSize, Offset: offset})
		if err != nil {
			return nil, err
		}
		for _, a := range page {
			in[a.ID] = true
		}
		if len(page) < maxListSize {
			return in, nil
		}
	}
}

// starredViews are a member's starred songs, albums, and artists, newest
// first.
type starredViews struct {
	songs   []catalog.SongView
	albums  []catalog.AlbumView
	artists []catalog.Artist
}

// starredViews reads the caller's starred items they can see, narrowed
// to the music folder musicFolderId names when it names one. A refusal
// is answered, and it reports false.
func (c *call) starredViews() (starredViews, bool) {
	folder, ok := c.folder()
	if !ok || !c.checkFolder(folder) {
		return starredViews{}, false
	}
	out, err := c.readStarred(folder)
	if err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	return out, true
}

func (c *call) readStarred(folder int64) (starredViews, error) {
	svc, ctx, h, v := c.stars(), c.r.Context(), c.s.cfg.Store, c.viewer()
	var out starredViews
	songIDs, err := svc.Starred(ctx, c.member.User, stars.Song)
	if err != nil {
		return out, err
	}
	albumIDs, err := svc.Starred(ctx, c.member.User, stars.Album)
	if err != nil {
		return out, err
	}
	artistIDs, err := svc.Starred(ctx, c.member.User, stars.Artist)
	if err != nil {
		return out, err
	}
	if out.songs, err = catalog.SongsByID(ctx, h, v, songIDs); err != nil {
		return out, err
	}
	if out.albums, err = catalog.AlbumsByID(ctx, h, v, albumIDs); err != nil {
		return out, err
	}
	if out.artists, err = catalog.ArtistsByID(ctx, h, v, artistIDs); err != nil {
		return out, err
	}
	if folder == 0 {
		return out, nil
	}
	if len(out.songs)+len(out.albums) > 0 {
		in, err := c.folderAlbums(folder)
		if err != nil {
			return out, err
		}
		out.albums = keep(out.albums, albumKey, in)
		out.songs = keep(out.songs, func(s catalog.SongView) id.ID { return s.Album }, in)
	}
	if len(out.artists) > 0 {
		credited, err := catalog.Artists(ctx, h, v, folder)
		if err != nil {
			return out, err
		}
		in := make(map[id.ID]bool, len(credited))
		for _, a := range credited {
			in[a.ID] = true
		}
		out.artists = keep(out.artists, func(a catalog.Artist) id.ID { return a.ID }, in)
	}
	return out, nil
}

// folderArtist is an Artist, the folder browse's form, as getStarred
// answers a starred artist.
type folderArtist struct {
	artistRef
	artistFields
}

// starred is a Starred: albums as a Child, artists in the folder
// browse's form.
type starred struct {
	Artist []folderArtist `json:"artist" xml:"artist"`
	Album  []albumChild   `json:"album" xml:"album"`
	Song   []song         `json:"song" xml:"song"`
}

// starred2 is a Starred2: albums and artists in their ID3 forms.
type starred2 struct {
	Artist []artist `json:"artist" xml:"artist"`
	Album  []album  `json:"album" xml:"album"`
	Song   []song   `json:"song" xml:"song"`
}

func wireSongs(list []catalog.SongView) []song {
	out := []song{}
	for _, s := range list {
		out = append(out, wireSong(s))
	}
	return out
}

func getStarred(c *call) {
	views, ok := c.starredViews()
	if !ok {
		return
	}
	out := starred{Artist: []folderArtist{}, Album: []albumChild{}, Song: wireSongs(views.songs)}
	for _, a := range views.artists {
		out.Artist = append(out.Artist, folderArtist{ID: a.ID.String(), Name: a.Name, item: a.ID})
	}
	for _, a := range views.albums {
		out.Album = append(out.Album, wireAlbumChild(a))
	}
	an := new(annotation).albumChildren(out.Album).songs(out.Song)
	for i := range out.Artist {
		an.artistItems = append(an.artistItems, &out.Artist[i].artistFields)
	}
	if !c.annotate(an) {
		return
	}
	c.reply(opensubsonic.Payload{Name: "starred", Value: out})
}

func getStarred2(c *call) {
	views, ok := c.starredViews()
	if !ok {
		return
	}
	out := starred2{Artist: []artist{}, Album: []album{}, Song: wireSongs(views.songs)}
	for _, a := range views.artists {
		out.Artist = append(out.Artist, wireArtist(a))
	}
	for _, a := range views.albums {
		out.Album = append(out.Album, wireAlbum(a))
	}
	if !c.annotate(new(annotation).artists(out.Artist).albums(out.Album).songs(out.Song)) {
		return
	}
	c.reply(opensubsonic.Payload{Name: "starred2", Value: out})
}
