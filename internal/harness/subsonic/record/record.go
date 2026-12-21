// Package record records a session: it drives each running reference
// server through a session spec's requests and writes what each answered.
// A spec parameter may name a fixture entity symbolically (artist:NAME,
// album:ARTIST/TITLE, song:ARTIST/ALBUM/TITLE, folder:PATH, or
// collection:NAME), or a playlist the session itself created
// (playlist:NAME), and the recorder resolves it to that server's id
// through the answers recorded before it.
package record

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/glw907/dubplate/internal/harness/subsonic/fixture"
	"github.com/glw907/dubplate/internal/harness/subsonic/session"
	"github.com/glw907/dubplate/internal/opensubsonic"
)

var (
	errBadSpec     = errors.New("bad session spec")
	errUnreachable = errors.New("no earlier response reaches the reference")
	errAmbiguous   = errors.New("reference matches more than one entity")
	errBadRef      = errors.New("malformed reference")
	errOutExists   = errors.New("output directory is not empty")
	errNoVersion   = errors.New("response carries no serverVersion")
	errNoFolder    = errors.New("no music folder lists exactly the collection's artists")

	errSpecMismatch    = errors.New("session was not recorded from the spec")
	errLibraryMismatch = errors.New("session was recorded over another library")
	errNotOne          = errors.New("a join records exactly one server")
)

// refKinds are the prefixes that mark a spec parameter value as a symbolic
// reference to a fixture entity. Every other value is sent as written.
var refKinds = []string{"artist:", "album:", "song:", "folder:", "collection:", "playlist:"}

// recordSpec is the committed list of requests a session records.
type recordSpec struct {
	Requests []specRequest `json:"requests"`
}

type specRequest struct {
	Endpoint string                 `json:"endpoint"`
	Format   opensubsonic.Format    `json:"format"`
	Params   map[string]paramValues `json:"params,omitempty"`
}

// paramValues are one parameter's values. A spec writes a single value as
// a string and a repeated parameter, such as scrobble's id, as a non-empty
// array of strings.
type paramValues []string

func (v *paramValues) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*v = paramValues{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return errors.New("a parameter is a string or an array of strings")
	}
	if len(many) == 0 {
		return errors.New("a parameter array lists no value")
	}
	*v = many
	return nil
}

// sessionRequest returns r as the session's request, parameters sorted by
// name and then by value, which is also the order they are sent in.
func (r specRequest) sessionRequest() session.Request {
	req := session.Request{Endpoint: r.Endpoint, Format: r.Format}
	for _, name := range slices.Sorted(maps.Keys(r.Params)) {
		for _, value := range slices.Sorted(slices.Values(r.Params[name])) {
			req.Params = append(req.Params, session.Param{Name: name, Value: value})
		}
	}
	return req
}

// loadRecordSpec reads and checks the spec at path; every problem found is
// reported in one error.
func loadRecordSpec(path string) ([]specRequest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read session spec: %w", err)
	}
	var spec recordSpec
	if err := json.Unmarshal(data, &spec, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errBadSpec, path, err)
	}
	if len(spec.Requests) == 0 {
		return nil, fmt.Errorf("%w: %s lists no requests", errBadSpec, path)
	}
	reqs := make([]session.Request, len(spec.Requests))
	for i, r := range spec.Requests {
		reqs[i] = r.sessionRequest()
	}
	if err := session.CheckRequests(reqs); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errBadSpec, path, err)
	}
	return spec.Requests, nil
}

// Server is one running reference server a recording drives.
type Server struct {
	Name   string
	Client *opensubsonic.Client
	// ImageDigest is read from the running image, never from the digest
	// file, so the session records what actually answered.
	ImageDigest string
	// Unserved lists the reference kinds, such as "folder:", the server
	// does not serve. A request whose parameters name one is not sent to
	// it, and the session holds no answer of its to that request.
	Unserved []string
}

// Starter starts the reference servers on the built collections. It
// returns them with the function that stops them, which Run calls once
// the servers have answered or failed.
type Starter func(ctx context.Context, built []fixture.BuiltCollection) ([]Server, func(), error)

// Config is one recording.
type Config struct {
	// Spec is the session spec file listing the requests to record.
	Spec string
	// Out is the session directory to create. It must be absent or empty.
	Out string
	// Collections are the fixture libraries the servers serve.
	Collections []fixture.Collection
	// Start runs the servers once the collections are built.
	Start Starter
}

// Run records cfg's session. It checks the spec and the output directory
// before it builds a library or starts a server, records every server,
// and writes the session only when each one answered every request.
func Run(ctx context.Context, cfg Config) error {
	reqs, err := loadRecordSpec(cfg.Spec)
	if err != nil {
		return err
	}
	if err := checkOut(cfg.Out); err != nil {
		return err
	}
	s := &session.Session{}
	for _, r := range reqs {
		s.Requests = append(s.Requests, r.sessionRequest())
	}
	additions, err := recordServers(ctx, cfg.Collections, cfg.Start, reqs, "")
	if err != nil {
		return err
	}
	for _, a := range additions {
		if s, err = s.Join(a); err != nil {
			return err
		}
	}
	return session.Write(cfg.Out, s)
}

// JoinConfig is one server joining a recorded session.
type JoinConfig struct {
	// Spec is the session spec the committed session was recorded from.
	Spec string
	// Session is the committed session directory, which Join only reads.
	Session string
	// Out is the directory the joined copy is written to. It must be
	// absent or empty.
	Out string
	// Collections are the fixture libraries the session was recorded
	// over.
	Collections []fixture.Collection
	// Start runs the one joining server once the collections are built.
	Start Starter
}

// Join records the one server cfg.Start runs and writes a copy of the
// committed session with its answers added. The committed session must
// hold every request of the spec and have been recorded over the same
// library, so the joined answers can be graded beside its own.
func Join(ctx context.Context, cfg JoinConfig) error {
	reqs, err := loadRecordSpec(cfg.Spec)
	if err != nil {
		return err
	}
	committed, err := session.Load(cfg.Session)
	if err != nil {
		return err
	}
	if err := checkOut(cfg.Out); err != nil {
		return err
	}
	byKey := make(map[string]bool, len(committed.Requests))
	for _, r := range committed.Requests {
		byKey[r.Key()] = true
	}
	var absent []string
	for _, r := range reqs {
		if key := r.sessionRequest().Key(); !byKey[key] {
			absent = append(absent, key)
		}
	}
	if len(absent) > 0 {
		return fmt.Errorf("%w: %s lacks %s", errSpecMismatch, cfg.Session, strings.Join(absent, ", "))
	}
	var digests []string
	for _, src := range committed.Sources {
		digests = append(digests, src.LibraryDigest)
	}
	slices.Sort(digests)
	if digests = slices.Compact(digests); len(digests) != 1 {
		return fmt.Errorf("%w: %s holds %d library digests", errLibraryMismatch, cfg.Session, len(digests))
	}
	additions, err := recordServers(ctx, cfg.Collections, cfg.Start, reqs, digests[0])
	if err != nil {
		return err
	}
	if len(additions) != 1 {
		return fmt.Errorf("%w: %d servers started", errNotOne, len(additions))
	}
	joined, err := committed.Join(additions[0])
	if err != nil {
		return err
	}
	return session.Write(cfg.Out, joined)
}

// checkOut refuses an output directory that holds anything.
func checkOut(out string) error {
	switch entries, err := os.ReadDir(out); {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return fmt.Errorf("output directory %s: %w", out, err)
	case len(entries) > 0:
		return fmt.Errorf("%w: %s", errOutExists, out)
	}
	return nil
}

// recordServers builds cols, starts the servers on them, and records each
// one through reqs. A non-empty
// digest is the library digest the build must match. It returns one
// addition per server, or every server's failure.
func recordServers(ctx context.Context, cols []fixture.Collection, start Starter, reqs []specRequest,
	digest string) ([]session.Addition, error) {
	root, err := os.MkdirTemp("", "dubplate-record-music-")
	if err != nil {
		return nil, fmt.Errorf("create library directory: %w", err)
	}
	defer func() { _ = os.RemoveAll(root) }()
	built, libraryDigest, err := fixture.BuildCollections(root, cols)
	if err != nil {
		return nil, err
	}
	if digest != "" && digest != libraryDigest {
		return nil, fmt.Errorf("%w: the session holds %s, the collections build %s", errLibraryMismatch, digest, libraryDigest)
	}
	servers, stop, err := start(ctx, built)
	if err != nil {
		return nil, err
	}
	defer stop()

	keyed := make([]session.Request, len(reqs))
	for i, r := range reqs {
		keyed[i] = r.sessionRequest()
	}
	sets := albumArtistSets(built)
	var additions []session.Addition
	var errs []error
	for _, srv := range servers {
		rec := &recorder{server: srv, collectionArtists: sets}
		if err := rec.record(ctx, reqs, keyed); err != nil {
			errs = append(errs, err)
			continue
		}
		additions = append(additions, session.Addition{
			Source: srv.Name,
			Meta: session.Source{
				LibraryDigest: libraryDigest, ImageDigest: srv.ImageDigest, ServerVersion: rec.version,
			},
			Resolutions: rec.resolved,
			Responses:   rec.responses,
		})
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if len(additions) == 0 {
		return nil, errors.New("no server recorded")
	}
	return additions, nil
}

// recorder drives one server through the spec.
type recorder struct {
	server Server
	// collectionArtists holds each collection's sorted, distinct album
	// artists by collection name.
	collectionArtists map[string][]string
	// folders holds the server's music folders, listed once a collection
	// key first asks.
	folders   []musicFolder
	version   string
	resolved  map[string]string
	responses map[string]session.Response
	seen      []seenResponse
}

// seenResponse is an earlier JSON answer a later reference may resolve
// against, keyed by the id its request carried.
type seenResponse struct {
	endpoint string
	id       string
	body     wireBody
}

// wireBody holds the members of a JSON answer that references resolve
// against.
type wireBody struct {
	Response struct {
		Artists wireIndex `json:"artists"`
		Indexes wireIndex `json:"indexes"`
		Artist  struct {
			Album []wireRef `json:"album"`
		} `json:"artist"`
		Album struct {
			Song []wireRef `json:"song"`
		} `json:"album"`
		Playlist  wireRef `json:"playlist"`
		Directory struct {
			Child []wireRef `json:"child"`
		} `json:"directory"`
	} `json:"subsonic-response"`
}

// wireIndex is the alphabetical index getArtists and getIndexes answer
// with.
type wireIndex struct {
	Index []struct {
		Artist []wireRef `json:"artist"`
	} `json:"index"`
}

// artists returns every entry of the index, in index order.
func (w wireIndex) artists() []wireRef {
	var all []wireRef
	for _, ix := range w.Index {
		all = append(all, ix.Artist...)
	}
	return all
}

type wireRef struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Title string `json:"title"`
	IsDir bool   `json:"isDir"`
}

// musicFolder is one music folder a server lists and the distinct artists
// a getArtists filtered by it lists, sorted.
type musicFolder struct {
	id      string
	artists []string
}

// albumArtistSets returns the sorted, distinct album artists of each built
// collection, by collection name.
func albumArtistSets(built []fixture.BuiltCollection) map[string][]string {
	sets := make(map[string][]string, len(built))
	for _, b := range built {
		var names []string
		for _, t := range b.Library.Tracks() {
			names = append(names, t.AlbumArtist)
		}
		slices.Sort(names)
		sets[b.Name] = slices.Compact(names)
	}
	return sets
}

func (r *recorder) record(ctx context.Context, reqs []specRequest, keyed []session.Request) error {
	r.resolved = map[string]string{}
	r.responses = map[string]session.Response{}
	for i, req := range reqs {
		if r.unserved(keyed[i]) {
			continue
		}
		at := fmt.Sprintf("%s: request %d (%s)", r.server.Name, i+1, req.Endpoint)
		q := url.Values{}
		for _, p := range keyed[i].Params {
			id, err := r.resolve(ctx, p.Value)
			if err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
			q.Add(p.Name, id)
		}
		// Do answers a nil error only with a response, and a failed
		// envelope, an *Error, is an answer the session records.
		resp, err := r.server.Client.Do(ctx, req.Endpoint, q, req.Format)
		if _, failed := errors.AsType[*opensubsonic.Error](err); err != nil && (resp == nil || !failed) {
			return fmt.Errorf("%s: %w", at, err)
		}
		switch v := resp.Envelope.ServerVersion; {
		case v == "":
			return fmt.Errorf("%s: %w", at, errNoVersion)
		case r.version == "":
			r.version = v
		case v != r.version:
			return fmt.Errorf("%s: serverVersion %q, earlier %q", at, v, r.version)
		}
		r.responses[keyed[i].Key()] = session.Response{
			Status:      resp.StatusCode,
			ContentType: resp.Header.Get("Content-Type"),
			Body:        resp.Body,
		}
		if req.Format != opensubsonic.JSON {
			continue
		}
		var body wireBody
		if err := json.Unmarshal(resp.Body, &body); err != nil {
			return fmt.Errorf("%s: decode answer: %w", at, err)
		}
		r.seen = append(r.seen, seenResponse{endpoint: req.Endpoint, id: q.Get("id"), body: body})
	}
	return nil
}

// unserved reports whether a parameter of req names a reference of a kind
// the server does not serve.
func (r *recorder) unserved(req session.Request) bool {
	for _, p := range req.Params {
		for _, kind := range r.server.Unserved {
			if strings.HasPrefix(p.Value, kind) {
				return true
			}
		}
	}
	return false
}

// resolve returns the wire value for a spec parameter value. A reference
// resolves through the answers recorded so far and lands in the resolution
// map; any other value is returned as written.
func (r *recorder) resolve(ctx context.Context, value string) (string, error) {
	if !slices.ContainsFunc(refKinds, func(k string) bool { return strings.HasPrefix(value, k) }) {
		return value, nil
	}
	if id, ok := r.resolved[value]; ok {
		return id, nil
	}
	var id string
	var err error
	if name, ok := strings.CutPrefix(value, "collection:"); ok {
		id, err = r.collectionFolder(ctx, name)
	} else {
		id, err = r.lookup(value)
	}
	if err != nil {
		return "", fmt.Errorf("reference %q: %w", value, err)
	}
	r.resolved[value] = id
	return id, nil
}

// collectionFolder returns the id of the music folder whose filtered
// getArtists lists exactly the artists of the named collection. It asks the
// server itself, since a folder's id and name are the server's to choose and
// the spec's order says nothing about them.
func (r *recorder) collectionFolder(ctx context.Context, name string) (string, error) {
	want, ok := r.collectionArtists[name]
	if !ok {
		return "", fmt.Errorf("%w: no --collection names %q", errBadRef, name)
	}
	if r.folders == nil {
		var err error
		if r.folders, err = r.listFolders(ctx); err != nil {
			return "", err
		}
	}
	var ids []string
	for _, f := range r.folders {
		if slices.Equal(f.artists, want) {
			ids = append(ids, f.id)
		}
	}
	return soleID("collection:"+name, ids, errNoFolder)
}

// listFolders asks the server for its music folders and, for each, the
// artists a getArtists filtered by it lists.
func (r *recorder) listFolders(ctx context.Context) ([]musicFolder, error) {
	var listed struct {
		Response struct {
			MusicFolders struct {
				MusicFolder []struct {
					ID jsontext.Value `json:"id"`
				} `json:"musicFolder"`
			} `json:"musicFolders"`
		} `json:"subsonic-response"`
	}
	if err := r.probe(ctx, "getMusicFolders", nil, &listed); err != nil {
		return nil, err
	}
	var folders []musicFolder
	for _, f := range listed.Response.MusicFolders.MusicFolder {
		id := folderID(f.ID)
		var body wireBody
		if err := r.probe(ctx, "getArtists", url.Values{"musicFolderId": {id}}, &body); err != nil {
			return nil, err
		}
		var names []string
		for _, a := range body.Response.Artists.artists() {
			names = append(names, a.Name)
		}
		slices.Sort(names)
		folders = append(folders, musicFolder{id: id, artists: slices.Compact(names)})
	}
	return folders, nil
}

// folderID returns a music folder id as a request parameter carries it: a
// JSON string's value, or the text of any other value, since servers send
// the id as a string or as a number.
func folderID(v jsontext.Value) string {
	var s string
	if json.Unmarshal(v, &s) == nil {
		return s
	}
	return string(v)
}

// probe issues a request the session does not record and decodes its JSON
// answer into into.
func (r *recorder) probe(ctx context.Context, endpoint string, q url.Values, into any) error {
	resp, err := r.server.Client.Do(ctx, endpoint, q, opensubsonic.JSON)
	if err != nil {
		return fmt.Errorf("probe %s: %w", endpoint, err)
	}
	if err := json.Unmarshal(resp.Body, into); err != nil {
		return fmt.Errorf("probe %s: decode answer: %w", endpoint, err)
	}
	return nil
}

// lookup walks the recorded answers from the reference's outermost entity
// inward, so a title that two artists share resolves through the artist the
// reference names and never by the title alone.
func (r *recorder) lookup(ref string) (string, error) {
	kind, rest, _ := strings.Cut(ref, ":")
	switch kind {
	case "artist":
		return soleID(ref, r.children("getArtists", "", func(b wireBody) []wireRef {
			return b.Response.Artists.artists()
		}, rest, func(c wireRef) string { return c.Name }), errUnreachable)
	case "album":
		artist, title, ok := strings.Cut(rest, "/")
		if !ok {
			return "", fmt.Errorf("%w: want album:ARTIST/TITLE", errBadRef)
		}
		parent, err := r.lookup("artist:" + artist)
		if err != nil {
			return "", err
		}
		return soleID(ref, r.children("getArtist", parent, func(b wireBody) []wireRef {
			return b.Response.Artist.Album
		}, title, func(c wireRef) string { return c.Name }), errUnreachable)
	case "song":
		parts := strings.SplitN(rest, "/", 3)
		if len(parts) != 3 {
			return "", fmt.Errorf("%w: want song:ARTIST/ALBUM/TITLE", errBadRef)
		}
		parent, err := r.lookup("album:" + parts[0] + "/" + parts[1])
		if err != nil {
			return "", err
		}
		return soleID(ref, r.children("getAlbum", parent, func(b wireBody) []wireRef {
			return b.Response.Album.Song
		}, parts[2], func(c wireRef) string { return c.Title }), errUnreachable)
	case "playlist":
		// A playlist exists only once the session creates it, so its id is
		// the one an earlier createPlaylist answer gave the playlist of that
		// name.
		return soleID(ref, r.children("createPlaylist", "", func(b wireBody) []wireRef {
			return []wireRef{b.Response.Playlist}
		}, rest, func(c wireRef) string { return c.Name }), errUnreachable)
	case "folder":
		segments := strings.Split(rest, "/")
		id, err := soleID(ref, r.children("getIndexes", "", func(b wireBody) []wireRef {
			return b.Response.Indexes.artists()
		}, segments[0], func(c wireRef) string { return c.Name }), errUnreachable)
		if err != nil {
			return "", err
		}
		for _, seg := range segments[1:] {
			id, err = soleID(ref, r.children("getMusicDirectory", id, func(b wireBody) []wireRef {
				return slices.DeleteFunc(slices.Clone(b.Response.Directory.Child), func(c wireRef) bool { return !c.IsDir })
			}, seg, func(c wireRef) string { return c.Title }), errUnreachable)
			if err != nil {
				return "", err
			}
		}
		return id, nil
	}
	return "", fmt.Errorf("%w: kind %q", errBadRef, kind)
}

// children returns the ids of every entry named want among the entries
// list extracts from earlier answers to endpoint. A parent of "" accepts
// any answer; otherwise only answers whose request carried that id count.
func (r *recorder) children(endpoint, parent string, list func(wireBody) []wireRef, want string, name func(wireRef) string) []string {
	var ids []string
	for _, s := range r.seen {
		if s.endpoint != endpoint || (parent != "" && s.id != parent) {
			continue
		}
		for _, c := range list(s.body) {
			if name(c) == want && !slices.Contains(ids, c.ID) {
				ids = append(ids, c.ID)
			}
		}
	}
	return ids
}

// soleID returns the single id of ids; no id is the error none.
func soleID(ref string, ids []string, none error) (string, error) {
	switch len(ids) {
	case 0:
		return "", fmt.Errorf("%w: %s", none, ref)
	case 1:
		return ids[0], nil
	}
	return "", fmt.Errorf("%w: %s matches %d entities", errAmbiguous, ref, len(ids))
}
