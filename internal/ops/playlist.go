package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// The playlist operations: who may edit a member's playlists (record
// 0092). A music app does everything else to a playlist.
const (
	OpListPlaylists      Op = "list_playlists"
	OpSetPlaylistEditors Op = "set_playlist_editors"
	OpLeavePlaylist      Op = "leave_playlist"
)

// An OtherMember is what one member reads of another: their id and
// their display name, never their username or their address.
type OtherMember struct {
	UserID      id.ID  `json:"user_id"`
	DisplayName string `json:"display_name"`
}

// An OwnPlaylist is one of the caller's playlists. SongCount, Duration,
// in whole seconds, and CoverHashes count only the songs the caller can
// see. CoverHashes holds the first four distinct covers of those songs,
// in the playlist's order, each a stored picture's name in lowercase
// hex. Editors are the members the caller names to change its songs, by
// display name. Owned is always true.
type OwnPlaylist struct {
	PlaylistID  id.ID         `json:"playlist_id"`
	Name        string        `json:"name"`
	SongCount   int           `json:"song_count"`
	Duration    int           `json:"duration"`
	CoverHashes []string      `json:"cover_hashes"`
	Owned       bool          `json:"owned"`
	Editors     []OtherMember `json:"editors"`
}

// A SharedPlaylist is a playlist another member owns that names the
// caller as an editor. Its counts and covers are the caller's, as an
// [OwnPlaylist]'s are. Owned is always false.
type SharedPlaylist struct {
	PlaylistID       id.ID    `json:"playlist_id"`
	Name             string   `json:"name"`
	SongCount        int      `json:"song_count"`
	Duration         int      `json:"duration"`
	CoverHashes      []string `json:"cover_hashes"`
	Owned            bool     `json:"owned"`
	OwnerDisplayName string   `json:"owner_display_name"`
}

// A ListPlaylistsRequest lists the playlists the caller may edit. It
// carries no fields.
type ListPlaylistsRequest struct{}

// A ListPlaylistsResponse carries the caller's own playlists and the
// ones that name them, each by name, and every other live member by
// display name, for the caller to name as editors.
type ListPlaylistsResponse struct {
	Yours   []OwnPlaylist    `json:"yours"`
	Shared  []SharedPlaylist `json:"shared"`
	Members []OtherMember    `json:"members"`
}

// A SetPlaylistEditorsRequest makes UserIDs the whole list of members
// who may edit the caller's playlist PlaylistID. An empty list names no
// one, and a request without the list changes nothing.
type SetPlaylistEditorsRequest struct {
	PlaylistID id.ID   `json:"playlist_id"`
	UserIDs    []id.ID `json:"user_ids"`
}

// A SetPlaylistEditorsResponse acknowledges a replaced list. It carries
// no fields.
type SetPlaylistEditorsResponse struct{}

// A LeavePlaylistRequest names a playlist that names the caller as an
// editor.
type LeavePlaylistRequest struct {
	PlaylistID id.ID `json:"playlist_id"`
}

// A LeavePlaylistResponse acknowledges a leaving. It carries no fields.
type LeavePlaylistResponse struct{}

// Playlists is what a caller reaches the playlist operations through.
type Playlists interface {
	// ListPlaylists reads the playlists the caller may edit and the
	// members they may name.
	ListPlaylists(ctx context.Context, actor identity.Actor, req ListPlaylistsRequest) (ListPlaylistsResponse, error)

	// SetPlaylistEditors replaces the editors of a playlist the caller
	// owns, whole or not at all. Any other playlist answers
	// [CodeNotFound], and an id that is not another live member's
	// [CodeInvalidRequest] with [DetailUnknownMember].
	SetPlaylistEditors(ctx context.Context, actor identity.Actor, req SetPlaylistEditorsRequest) (SetPlaylistEditorsResponse, error)

	// LeavePlaylist removes the caller from a playlist's editors. A
	// playlist that does not name them answers [CodeNotFound].
	LeavePlaylist(ctx context.Context, actor identity.Actor, req LeavePlaylistRequest) (LeavePlaylistResponse, error)
}
