package subsonic

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/playlist"
)

// playlistsEndpoints answers the playlists a member owns or may read.
// The playlist service enforces who may see and change each one; these
// methods read the request, filter each playlist's songs to the ones the
// member can see, and write the answer.
var playlistsEndpoints = map[string]handler{
	"createPlaylist": createPlaylist,
	"updatePlaylist": updatePlaylist,
	"deletePlaylist": deletePlaylist,
	"getPlaylists":   getPlaylists,
	"getPlaylist":    getPlaylist,
}

// wirePlaylist is a Playlist. owner is the caller's username on their
// own playlists and the owner's display name on another member's, so no
// member reads another's username; allowedUser is never sent, for the
// same reason. songCount, duration, and coverArt count only the songs
// the caller can see. public and readonly are always sent.
type wirePlaylist struct {
	ID        string `json:"id" xml:"id,attr"`
	Name      string `json:"name" xml:"name,attr"`
	Comment   string `json:"comment,omitempty" xml:"comment,attr,omitempty"`
	Owner     string `json:"owner" xml:"owner,attr"`
	Public    bool   `json:"public" xml:"public,attr"`
	SongCount int    `json:"songCount" xml:"songCount,attr"`
	Duration  int    `json:"duration" xml:"duration,attr"`
	Created   string `json:"created" xml:"created,attr"`
	Changed   string `json:"changed" xml:"changed,attr"`
	CoverArt  string `json:"coverArt,omitempty" xml:"coverArt,attr,omitempty"`
	Readonly  bool   `json:"readonly" xml:"readonly,attr"`
}

// playlistWithSongs is a PlaylistWithSongs: at most [maxListSize] of
// the songs the caller can see, in stored order.
type playlistWithSongs struct {
	wirePlaylist
	Entry []song `json:"entry" xml:"entry"`
}

type wirePlaylists struct {
	Playlist []wirePlaylist `json:"playlist" xml:"playlist"`
}

func (c *call) playlists() *playlist.Service {
	return playlist.New(playlist.Config{Store: c.s.cfg.Store, Now: c.s.cfg.Now})
}

// createPlaylist makes a playlist of the songs a request names, or, with
// playlistId, makes them the whole list of songs the caller sees in a
// playlist they own or are named to edit. It answers the playlist with
// its songs.
func createPlaylist(c *call) {
	songs, ok := c.visibleSongs(c.query["songId"])
	if !ok {
		return
	}
	ctx, svc, name := c.r.Context(), c.playlists(), c.query.Get("name")
	raw := c.query.Get("playlistId")
	if raw == "" {
		v, err := svc.Create(ctx, c.member.User, name, songs)
		if err != nil {
			c.playlistFailed(err)
			return
		}
		c.answerPlaylist(v)
		return
	}
	v, err := id.Parse(raw)
	if err != nil {
		notFound(c)
		return
	}
	if err := svc.Replace(ctx, c.member.User, v, name, songs, c.seen); err != nil {
		c.playlistFailed(err)
		return
	}
	c.answerPlaylist(v)
}

// updatePlaylist applies a request's changes to a playlist as one write:
// the owner's name, comment, and public, and the songs to remove, by
// their index among the songs the caller sees, and to add. Every value
// is read before the write, so a refused one changes nothing.
func updatePlaylist(c *call) {
	raw := c.query.Get("playlistId")
	if raw == "" {
		c.missing("playlistId")
		return
	}
	v, err := id.Parse(raw)
	if err != nil {
		notFound(c)
		return
	}
	var e playlist.Edit
	if c.query.Has("name") {
		e.Name = new(c.query.Get("name"))
	}
	if c.query.Has("comment") {
		e.Comment = new(c.query.Get("comment"))
	}
	switch c.query.Get("public") {
	case "true":
		e.Public = new(true)
	case "false":
		e.Public = new(false)
	case "":
		if c.query.Has("public") {
			c.invalid("public")
			return
		}
	default:
		c.invalid("public")
		return
	}
	for _, r := range c.query["songIndexToRemove"] {
		i, err := strconv.Atoi(r)
		if err != nil {
			c.invalid("songIndexToRemove")
			return
		}
		e.Remove = append(e.Remove, i)
	}
	var ok bool
	if e.Add, ok = c.visibleSongs(c.query["songIdToAdd"]); !ok {
		return
	}
	if err := c.playlists().Update(c.r.Context(), c.member.User, v, e, c.seen); err != nil {
		c.playlistFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// seen reports which of tracks the caller can see, for the playlist
// service's edits.
func (c *call) seen(ctx context.Context, tracks []id.ID) (map[id.ID]bool, error) {
	songs, err := c.songsByID(ctx, tracks)
	if err != nil {
		return nil, err
	}
	out := make(map[id.ID]bool, len(songs))
	for v := range songs {
		out[v] = true
	}
	return out, nil
}

func deletePlaylist(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	if err := c.playlists().Delete(c.r.Context(), c.member.User, v); err != nil {
		c.playlistFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

func getPlaylist(c *call) {
	v, ok := c.id()
	if !ok {
		return
	}
	c.answerPlaylist(v)
}

// getPlaylists answers every playlist the caller can see. username may
// name only the caller: no member lists another's playlists.
func getPlaylists(c *call) {
	if u := c.query.Get("username"); u != "" && !strings.EqualFold(u, c.member.Username) {
		c.fail(codeNotAuthorized, "A member can list only their own playlists.")
		return
	}
	list, err := c.playlists().List(c.r.Context(), c.member.User)
	if err != nil {
		c.playlistFailed(err)
		return
	}
	// Each song is read once, however many playlists hold it.
	var tracks []id.ID
	named := map[id.ID]bool{}
	for _, p := range list {
		for _, t := range p.Tracks {
			if !named[t] {
				named[t] = true
				tracks = append(tracks, t)
			}
		}
	}
	seen, ok := c.songsSeen(tracks)
	if !ok {
		return
	}
	out := wirePlaylists{Playlist: []wirePlaylist{}}
	for _, p := range list {
		w, _ := c.wirePlaylist(p, seen)
		out.Playlist = append(out.Playlist, w)
	}
	c.reply(opensubsonic.Payload{Name: "playlists", Value: out})
}

// answerPlaylist answers the playlist v with the songs the caller can
// see, or error 70 when they cannot see it.
func (c *call) answerPlaylist(v id.ID) {
	p, err := c.playlists().Get(c.r.Context(), c.member.User, v)
	if err != nil {
		c.playlistFailed(err)
		return
	}
	seen, ok := c.songsSeen(p.Tracks)
	if !ok {
		return
	}
	w, songs := c.wirePlaylist(p, seen)
	out := playlistWithSongs{wirePlaylist: w, Entry: []song{}}
	for _, s := range songs[:min(len(songs), maxListSize)] {
		out.Entry = append(out.Entry, wireSong(s))
	}
	if !c.annotate(new(annotation).songs(out.Entry)) {
		return
	}
	c.reply(opensubsonic.Payload{Name: "playlist", Value: out})
}

// songsSeen reads the songs of tracks the caller can see, by id. A
// failed read is answered, and songsSeen reports false.
func (c *call) songsSeen(tracks []id.ID) (map[id.ID]catalog.SongView, bool) {
	seen, err := c.songsByID(c.r.Context(), tracks)
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	return seen, true
}

// songsByID reads the songs of tracks the caller can see, by id.
func (c *call) songsByID(ctx context.Context, tracks []id.ID) (map[id.ID]catalog.SongView, error) {
	songs, err := catalog.SongsByID(ctx, c.s.cfg.Store, c.viewer(), tracks)
	if err != nil {
		return nil, err
	}
	seen := make(map[id.ID]catalog.SongView, len(songs))
	for _, s := range songs {
		seen[s.ID] = s
	}
	return seen, nil
}

// wirePlaylist is p on the wire for the caller, who sees the songs in
// seen, and those of p's songs in stored order.
func (c *call) wirePlaylist(p playlist.Playlist, seen map[id.ID]catalog.SongView) (wirePlaylist, []catalog.SongView) {
	mine := p.Owner == c.member.User
	w := wirePlaylist{
		ID: p.ID.String(), Name: p.Name, Comment: p.Comment, Owner: p.OwnerName, Public: p.Public,
		Created: wireTime(p.Created), Changed: wireTime(p.Changed), Readonly: !mine,
	}
	if mine {
		w.Owner = c.member.Username
	}
	var songs []catalog.SongView
	for _, t := range p.Tracks {
		s, ok := seen[t]
		if !ok {
			continue
		}
		songs = append(songs, s)
		w.Duration += s.Duration
	}
	w.SongCount = len(songs)
	if len(songs) > 0 {
		w.CoverArt = songs[0].Album.String()
	}
	return w, songs
}

// visibleSongs parses raw, the songId values of a request, as songs the
// caller can see, in order. An id that is malformed, unknown, or hidden
// from the caller is answered as error 70, and visibleSongs reports
// false, so no write names a song its writer cannot see at the time of
// the check. Every read filters the songs again under its own viewer.
func (c *call) visibleSongs(raw []string) ([]id.ID, bool) {
	var ids []id.ID
	for _, r := range raw {
		if r == "" {
			continue
		}
		v, err := id.Parse(r)
		if err != nil {
			notFound(c)
			return nil, false
		}
		ids = append(ids, v)
	}
	songs, err := catalog.SongsByID(c.r.Context(), c.s.cfg.Store, c.viewer(), ids)
	if err != nil {
		c.readFailed(err)
		return nil, false
	}
	if len(songs) != len(ids) {
		notFound(c)
		return nil, false
	}
	return ids, true
}

// playlistFailed answers err from the playlist service: a playlist the
// caller cannot see as error 70, a change they may not make as error 50
// in the words the member-state spec gives it, a create with no name as
// error 10, an index to remove out of range as error 0, and any other
// error, logged, as error 0.
func (c *call) playlistFailed(err error) {
	switch {
	case errors.Is(err, playlist.ErrNotFound):
		notFound(c)
	case errors.Is(err, playlist.ErrNotEditor):
		c.fail(codeNotAuthorized, "Only the playlist’s owner and the members they name can change it.")
	case errors.Is(err, playlist.ErrNotOwner):
		c.fail(codeNotAuthorized, "Only the playlist’s owner can rename or delete it.")
	case errors.Is(err, playlist.ErrIndex):
		c.invalid("songIndexToRemove")
	case errors.Is(err, playlist.ErrNoName):
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: name.")
	default:
		c.s.cfg.Logger.Error("subsonic: keep a playlist", "method", c.method, "error", err)
		c.fail(opensubsonic.CodeGeneric, "The server could not keep the playlist.")
	}
}
