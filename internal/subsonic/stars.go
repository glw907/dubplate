package subsonic

import (
	"errors"
	"strconv"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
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

func star(c *call) {
	items, ok := c.starItems()
	if !ok {
		return
	}
	if err := c.stars().Star(c.r.Context(), c.member.User, items); err != nil {
		c.starsFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

func unstar(c *call) {
	items, ok := c.starItems()
	if !ok {
		return
	}
	if err := c.stars().Unstar(c.r.Context(), c.member.User, items); err != nil {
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
	rating, err := strconv.Atoi(text)
	if err != nil || rating < 0 || rating > 5 {
		c.invalid("rating")
		return
	}
	items, ok := c.visibleItems([]string{raw}, nil, nil)
	if !ok {
		return
	}
	if err := c.stars().Rate(c.r.Context(), c.member.User, items[0], rating); err != nil {
		c.starsFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// starItems reads the items star and unstar name: each id, albumId,
// and artistId value. A request that names none is answered as error
// 10, and one naming an item the caller cannot see as error 70; either
// reports false, so no write takes part of a batch.
func (c *call) starItems() ([]stars.Item, bool) {
	ids, albums, artists := nonEmpty(c.query["id"]), nonEmpty(c.query["albumId"]), nonEmpty(c.query["artistId"])
	if len(ids)+len(albums)+len(artists) == 0 {
		c.missing("id")
		return nil, false
	}
	return c.visibleItems(ids, albums, artists)
}

func nonEmpty(raw []string) []string {
	var out []string
	for _, r := range raw {
		if r != "" {
			out = append(out, r)
		}
	}
	return out
}

// visibleItems parses ids, each a song, an album, or an artist, albums,
// and artists as items the caller can see, in that order, each item
// once. An id that is malformed, unknown, hidden from the caller, or of
// another kind than its parameter names is answered as error 70, as
// browse answers one, and visibleItems reports false.
func (c *call) visibleItems(ids, albums, artists []string) ([]stars.Item, bool) {
	var items []stars.Item
	named := map[stars.Item]bool{}
	add := func(kind stars.Kind, found []id.ID) {
		for _, v := range found {
			if it := (stars.Item{Kind: kind, ID: v}); !named[it] {
				named[it] = true
				items = append(items, it)
			}
		}
	}
	bare, ok := parseIDs(c, ids)
	if !ok {
		return nil, false
	}
	asAlbum, ok := parseIDs(c, albums)
	if !ok {
		return nil, false
	}
	asArtist, ok := parseIDs(c, artists)
	if !ok {
		return nil, false
	}
	ctx, h, v := c.r.Context(), c.s.cfg.Store, c.viewer()
	songs, err := catalog.SongsByID(ctx, h, v, bare)
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	songIDs := songViewIDs(songs)
	add(stars.Song, songIDs)
	rest := without(bare, songIDs)
	albumViews, err := catalog.AlbumsByID(ctx, h, v, append(rest, asAlbum...))
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	albumIDs := albumViewIDs(albumViews)
	add(stars.Album, albumIDs)
	rest, asAlbum = without(rest, albumIDs), without(asAlbum, albumIDs)
	artistViews, err := catalog.ArtistsByID(ctx, h, v, append(rest, asArtist...))
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	artistIDs := make([]id.ID, len(artistViews))
	for i, a := range artistViews {
		artistIDs[i] = a.ID
	}
	add(stars.Artist, artistIDs)
	if len(without(rest, artistIDs))+len(asAlbum)+len(without(asArtist, artistIDs)) > 0 {
		notFound(c)
		return nil, false
	}
	return items, true
}

// parseIDs parses raw as ids, answering a malformed one as error 70.
func parseIDs(c *call, raw []string) ([]id.ID, bool) {
	out := make([]id.ID, 0, len(raw))
	for _, r := range raw {
		v, err := id.Parse(r)
		if err != nil {
			notFound(c)
			return nil, false
		}
		out = append(out, v)
	}
	return out, true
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

func songViewIDs(list []catalog.SongView) []id.ID {
	out := make([]id.ID, len(list))
	for i, s := range list {
		out[i] = s.ID
	}
	return out
}

func albumViewIDs(list []catalog.AlbumView) []id.ID {
	out := make([]id.ID, len(list))
	for i, a := range list {
		out[i] = a.ID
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
// member's own stars and ratings.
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
	fill := func(kind stars.Kind, f *memberFields) {
		m := marks[stars.Item{Kind: kind, ID: f.item}]
		if !m.Starred.IsZero() {
			f.Starred = wireTime(m.Starred)
		}
		f.UserRating = m.Rating
	}
	for _, f := range a.songItems {
		fill(stars.Song, f)
	}
	for _, f := range a.albumItems {
		fill(stars.Album, f)
	}
	for _, f := range a.artistItems {
		if m := marks[stars.Item{Kind: stars.Artist, ID: f.item}]; !m.Starred.IsZero() {
			f.Starred = wireTime(m.Starred)
		}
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
	if err != nil {
		return nil, err
	}
	albums, err := catalog.AlbumsByID(ctx, c.s.cfg.Store, c.viewer(), ids)
	if err != nil {
		return nil, err
	}
	if q.Folder != 0 {
		in, err := c.folderAlbums(q.Folder)
		if err != nil {
			return nil, err
		}
		albums = keepAlbums(albums, in)
	}
	return albums[min(q.Offset, len(albums)):min(q.Offset+q.Size, len(albums))], nil
}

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

func keepAlbums(list []catalog.AlbumView, in map[id.ID]bool) []catalog.AlbumView {
	var out []catalog.AlbumView
	for _, a := range list {
		if in[a.ID] {
			out = append(out, a)
		}
	}
	return out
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
	svc, ctx, h, v := c.stars(), c.r.Context(), c.s.cfg.Store, c.viewer()
	var out starredViews
	ids := map[stars.Kind][]id.ID{}
	for _, kind := range []stars.Kind{stars.Song, stars.Album, stars.Artist} {
		list, err := svc.Starred(ctx, c.member.User, kind)
		if err != nil {
			c.starsFailed(err)
			return starredViews{}, false
		}
		ids[kind] = list
	}
	var err error
	if out.songs, err = catalog.SongsByID(ctx, h, v, ids[stars.Song]); err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	if out.albums, err = catalog.AlbumsByID(ctx, h, v, ids[stars.Album]); err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	if out.artists, err = catalog.ArtistsByID(ctx, h, v, ids[stars.Artist]); err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	if folder == 0 {
		return out, true
	}
	in, err := c.folderAlbums(folder)
	if err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	out.albums = keepAlbums(out.albums, in)
	var songs []catalog.SongView
	for _, s := range out.songs {
		if in[s.Album] {
			songs = append(songs, s)
		}
	}
	out.songs = songs
	credited, err := catalog.Artists(ctx, h, v, folder)
	if err != nil {
		c.readFailed(err)
		return starredViews{}, false
	}
	inFolder := map[id.ID]bool{}
	for _, a := range credited {
		inFolder[a.ID] = true
	}
	var artists []catalog.Artist
	for _, a := range out.artists {
		if inFolder[a.ID] {
			artists = append(artists, a)
		}
	}
	out.artists = artists
	return out, true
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
