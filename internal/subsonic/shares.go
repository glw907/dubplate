package subsonic

import (
	"errors"
	"net/url"
	"path"
	"strconv"
	"time"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/opensubsonic"
	"github.com/glw907/dubplate/internal/share"
)

// sharesEndpoints manages a member's shared links. The share service
// enforces every bound; these methods read the request and write the
// answer. The owner is the signed-in member, and a request's owner,
// user, or username parameter is never read.
var sharesEndpoints = map[string]handler{
	"getShares":   getShares,
	"createShare": createShare,
	"updateShare": updateShare,
	"deleteShare": deleteShare,
}

// listenPath is the web app's share page, under the owned prefix. The
// link carries its token in the fragment, which no request sends.
const listenPath = "listen"

// wireShare is a Share. description and lastVisited are omitted when
// empty; expires is always set, since every share expires.
type wireShare struct {
	ID          string `json:"id" xml:"id,attr"`
	URL         string `json:"url" xml:"url,attr"`
	Description string `json:"description,omitempty" xml:"description,attr,omitempty"`
	Username    string `json:"username" xml:"username,attr"`
	Created     string `json:"created" xml:"created,attr"`
	Expires     string `json:"expires" xml:"expires,attr"`
	LastVisited string `json:"lastVisited,omitempty" xml:"lastVisited,attr,omitempty"`
	VisitCount  int    `json:"visitCount" xml:"visitCount,attr"`
	Entry       []song `json:"entry" xml:"entry"`
}

type wireShares struct {
	Share []wireShare `json:"share" xml:"share"`
}

func (c *call) shares() *share.Service {
	return share.New(share.Config{Store: c.s.cfg.Store, Now: c.s.cfg.Now, Token: c.s.cfg.ShareToken})
}

// createShare answers the one share it makes, in a shares element.
func createShare(c *call) {
	items := c.query["id"]
	if len(items) == 0 || len(items) == 1 && items[0] == "" {
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: id.")
		return
	}
	sh, err := c.shares().Create(c.r.Context(), c.member.Username, items, c.query.Get("description"), expiry(c.query.Get("expires")))
	if err != nil {
		c.shareFailed(err)
		return
	}
	w, ok := c.wireShare(sh)
	if !ok {
		return
	}
	c.reply(opensubsonic.Payload{Name: "shares", Value: wireShares{Share: []wireShare{w}}})
}

// updateShare changes the description or the expiry a request sends,
// and resumes a share paused once.
func updateShare(c *call) {
	raw, ok := c.shareID()
	if !ok {
		return
	}
	var e share.Edit
	if c.query.Has("description") {
		d := c.query.Get("description")
		e.Description = &d
	}
	if c.query.Has("expires") {
		t := expiry(c.query.Get("expires"))
		e.Expires = &t
	}
	if err := c.shares().Update(c.r.Context(), c.member.Username, raw, e); err != nil {
		c.shareFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

func deleteShare(c *call) {
	raw, ok := c.shareID()
	if !ok {
		return
	}
	if err := c.shares().Delete(c.r.Context(), c.member.Username, raw); err != nil {
		c.shareFailed(err)
		return
	}
	c.reply(opensubsonic.Payload{})
}

// getShares answers the member's own shares, never another member's.
func getShares(c *call) {
	list, err := c.shares().List(c.r.Context(), c.member.Username)
	if err != nil {
		c.shareFailed(err)
		return
	}
	out := wireShares{Share: []wireShare{}}
	for _, sh := range list {
		w, ok := c.wireShare(sh)
		if !ok {
			return
		}
		out.Share = append(out.Share, w)
	}
	c.reply(opensubsonic.Payload{Name: "shares", Value: out})
}

// shareID reads the id of the share a request names, answering a
// missing one as error 10.
func (c *call) shareID() (string, bool) {
	raw := c.query.Get("id")
	if raw == "" {
		c.fail(opensubsonic.CodeMissingParameter, "Required parameter is missing: id.")
		return "", false
	}
	return raw, true
}

// expiry is the time an expires parameter of s names, in milliseconds
// since 1970, and zero, no expiry, when s is absent, zero, negative, or
// not a whole number. The share service clamps whatever it gets.
func expiry(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(n)
}

// shareNotKept is the message of a share the server did not keep.
const shareNotKept = "The server could not keep the share."

// shareFailed answers err from the share service: a refused item as
// error 50, an id the member cannot see as error 70, and any other
// error, logged, as error 0. A share past the member's cap is the
// member's doing and no fault, so it is logged at INFO.
func (c *call) shareFailed(err error) {
	switch {
	case errors.Is(err, share.ErrNotShareable):
		c.fail(codeNotAuthorized, "dubplate shares one song or one album at a time.")
	case errors.Is(err, share.ErrNotFound):
		notFound(c)
	case errors.Is(err, share.ErrCapped):
		c.s.cfg.Logger.Info("subsonic: share refused", "method", c.method, "error", err)
		c.fail(opensubsonic.CodeGeneric, shareNotKept)
	default:
		c.s.cfg.Logger.Error("subsonic: keep a share", "method", c.method, "error", err)
		c.fail(opensubsonic.CodeGeneric, shareNotKept)
	}
}

// wireShare is sh on the wire, with the songs it shares as the owner
// sees them now: a song or an album since hidden from them is listed
// with no entries. A failed read is answered, and wireShare reports
// false.
func (c *call) wireShare(sh share.Share) (wireShare, bool) {
	ctx, h, viewer := c.r.Context(), c.s.cfg.Store, catalog.Viewer(sh.Owner)
	var songs []catalog.SongView
	var err error
	if !sh.Track.IsZero() {
		var s catalog.SongView
		if s, err = catalog.ReadSong(ctx, h, viewer, sh.Track); err == nil {
			songs = []catalog.SongView{s}
		}
	} else {
		_, songs, err = catalog.AlbumSongs(ctx, h, viewer, sh.Album)
	}
	if err != nil && !errors.Is(err, catalog.ErrNotFound) {
		c.readFailed(err)
		return wireShare{}, false
	}
	entries := []song{}
	for _, s := range songs {
		entries = append(entries, wireSong(s))
	}
	w := wireShare{
		ID: sh.ID.String(), URL: c.s.shareLink(sh.Token), Description: sh.Description, Username: sh.Owner,
		Created: wireTime(sh.Created), Expires: wireTime(sh.Expires), VisitCount: sh.Listeners, Entry: entries,
	}
	if !sh.LastListener.IsZero() {
		w.LastVisited = wireTime(sh.LastListener)
	}
	return w, true
}

// shareLink is the share page's address for token: the public URL, the
// owned prefix, the listen document, and the token in the fragment.
func (s *Server) shareLink(token string) string {
	u, err := url.Parse(s.cfg.PublicURL)
	if err != nil {
		u = &url.URL{}
	}
	// JoinPath leaves a URL with no path relative, so the path is rooted
	// here.
	u.Path, u.RawPath = path.Join("/", u.Path, s.cfg.Prefix, listenPath), ""
	u.Fragment = "s=" + token
	return u.String()
}
