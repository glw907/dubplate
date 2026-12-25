package ops

import (
	"context"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The album note operations: the albums a member added, and the note
// music apps show with each.
const (
	OpListMyAlbums Op = "list_my_albums"
	OpSetAlbumNote Op = "set_album_note"
)

// A ListMyAlbumsRequest asks for one page of albums, after skipping the
// first Offset. All, which only an admin may set, asks for every album
// the caller can see in place of the ones they added. Search narrows an
// All list to the albums it finds by artist or title.
type ListMyAlbumsRequest struct {
	All    bool   `json:"all,omitempty"`
	Search string `json:"search,omitempty"`
	Offset int    `json:"offset,omitempty"`
}

// A NotedAlbum is one album with its note, "" when it has none the
// caller may read. CoverHash is the album's stored picture's name in
// lowercase hex, nil when it has no cover. Source is where the adder
// said the music came from, or "folder_admit". Yours says the caller
// added the album. AdderDisplayName is nil except in an All list.
type NotedAlbum struct {
	AlbumID          id.ID     `json:"album_id"`
	Title            string    `json:"title"`
	Artist           string    `json:"artist"`
	CoverHash        *string   `json:"cover_hash"`
	AddedAt          time.Time `json:"added_at"`
	Source           string    `json:"source"`
	Note             string    `json:"note"`
	Yours            bool      `json:"yours"`
	AdderDisplayName *string   `json:"adder_display_name"`
}

// A ListMyAlbumsResponse carries one page of at most 50 albums, the
// newest first, and the count of albums on every page.
type ListMyAlbumsResponse struct {
	Albums []NotedAlbum `json:"albums"`
	Total  int          `json:"total"`
}

// A SetAlbumNoteRequest makes Note the album's note. Empty text deletes
// the note, and a request without a note changes nothing.
type SetAlbumNoteRequest struct {
	AlbumID id.ID   `json:"album_id"`
	Note    *string `json:"note"`
}

// A SetAlbumNoteResponse acknowledges a written note. It carries no
// fields.
type SetAlbumNoteResponse struct{}

// AlbumNotes is what a caller reaches the album note operations through.
// Each takes the privilege the caller's session holds. An admin reads
// and writes as their own viewer, so another member's private album
// stays hidden from them.
type AlbumNotes interface {
	// ListMyAlbums reads a page of albums. All answers [CodeForbidden]
	// to a member.
	ListMyAlbums(ctx context.Context, actor identity.Actor, granted Privilege, req ListMyAlbumsRequest) (ListMyAlbumsResponse, error)

	// SetAlbumNote writes or deletes an album's note. An album the
	// caller cannot see answers [CodeNotFound], one they neither added
	// nor administer [CodeForbidden], and a note past the limit
	// [CodeInvalidRequest] with [DetailNoteTooLong].
	SetAlbumNote(ctx context.Context, actor identity.Actor, granted Privilege, req SetAlbumNoteRequest) (SetAlbumNoteResponse, error)
}
