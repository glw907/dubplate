// Package playlistops serves the playlist operations ([ops.Playlists])
// over a [playlist.Service]. It lives apart from playlist so that the
// music API, which keeps playlists through that package, never imports
// the operation vocabulary.
package playlistops

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/playlist"
	"github.com/glw907/dubplate/internal/store"
)

// maxCovers is how many covers a playlist's row draws, as a grid of two
// by two.
const maxCovers = 4

// A Service answers the playlist operations.
type Service struct {
	h         *store.Handle
	playlists *playlist.Service
}

// New returns the operations over playlists, which keeps its rows in the
// store h holds.
func New(h *store.Handle, playlists *playlist.Service) *Service {
	return &Service{h: h, playlists: playlists}
}

// ListPlaylists implements [ops.Playlists].
func (v *Service) ListPlaylists(ctx context.Context, actor identity.Actor, _ ops.ListPlaylistsRequest) (ops.ListPlaylistsResponse, error) {
	caller := actor.UserID()
	lists, err := v.playlists.Editable(ctx, caller)
	if err != nil {
		return ops.ListPlaylistsResponse{}, err
	}
	editors, err := v.playlists.Editors(ctx, caller)
	if err != nil {
		return ops.ListPlaylistsResponse{}, err
	}
	others, err := member.Others(ctx, v.h, caller)
	if err != nil {
		return ops.ListPlaylistsResponse{}, err
	}
	songs, err := v.songsOf(ctx, caller, lists)
	if err != nil {
		return ops.ListPlaylistsResponse{}, err
	}

	// A JSON client reads an empty list, never null.
	resp := ops.ListPlaylistsResponse{Yours: []ops.OwnPlaylist{}, Shared: []ops.SharedPlaylist{}, Members: make([]ops.OtherMember, 0, len(others))}
	for _, o := range others {
		resp.Members = append(resp.Members, ops.OtherMember{UserID: id.ID(o.ID), DisplayName: o.DisplayName})
	}
	for _, l := range lists {
		s := songs.summarize(l.Tracks)
		if l.Owner != caller {
			resp.Shared = append(resp.Shared, ops.SharedPlaylist{
				PlaylistID: l.ID, Name: l.Name, SongCount: s.count, Duration: s.duration, CoverHashes: s.covers,
				OwnerDisplayName: l.OwnerName,
			})
			continue
		}
		named := []ops.OtherMember{}
		for _, m := range resp.Members {
			if slices.Contains(editors[l.ID], identity.UserID(m.UserID)) {
				named = append(named, m)
			}
		}
		resp.Yours = append(resp.Yours, ops.OwnPlaylist{
			PlaylistID: l.ID, Name: l.Name, SongCount: s.count, Duration: s.duration, CoverHashes: s.covers,
			Owned: true, Editors: named,
		})
	}
	return resp, nil
}

// visibleSongs is what one member can see of the songs some playlists
// hold.
type visibleSongs struct {
	songs map[id.ID]catalog.SongView
	// covers holds each album's cover hash, an album with none left out.
	covers map[id.ID][]byte
}

// songsOf reads what caller can see of the songs lists hold, each once
// however many playlists hold it.
func (v *Service) songsOf(ctx context.Context, caller identity.UserID, lists []playlist.Playlist) (visibleSongs, error) {
	viewer, err := catalog.ViewerOf(ctx, v.h, caller)
	if err != nil {
		return visibleSongs{}, err
	}
	tracks := map[id.ID]bool{}
	for _, l := range lists {
		for _, t := range l.Tracks {
			tracks[t] = true
		}
	}
	songs, err := catalog.SongsByID(ctx, v.h, viewer, slices.Collect(maps.Keys(tracks)))
	if err != nil {
		return visibleSongs{}, err
	}
	s := visibleSongs{songs: make(map[id.ID]catalog.SongView, len(songs))}
	albums := map[id.ID]bool{}
	for _, song := range songs {
		s.songs[song.ID] = song
		albums[song.Album] = true
	}
	s.covers, err = catalog.Covers(ctx, v.h, viewer, slices.Collect(maps.Keys(albums)))
	return s, err
}

// A summary is a playlist's row: the count and length, in seconds, of
// its visible songs, and the first covers they carry.
type summary struct {
	count, duration int
	covers          []string
}

func (s visibleSongs) summarize(tracks []id.ID) summary {
	out := summary{covers: []string{}}
	for _, t := range tracks {
		song, ok := s.songs[t]
		if !ok {
			continue
		}
		out.count++
		out.duration += song.Duration
		cover := hex.EncodeToString(s.covers[song.Album])
		if cover != "" && len(out.covers) < maxCovers && !slices.Contains(out.covers, cover) {
			out.covers = append(out.covers, cover)
		}
	}
	return out
}

// SetPlaylistEditors implements [ops.Playlists].
func (v *Service) SetPlaylistEditors(ctx context.Context, actor identity.Actor, req ops.SetPlaylistEditorsRequest) (ops.SetPlaylistEditorsResponse, error) {
	if req.UserIDs == nil {
		return ops.SetPlaylistEditorsResponse{}, ops.NewError(ops.CodeInvalidRequest, "user_ids is required")
	}
	editors := make([]identity.UserID, len(req.UserIDs))
	for i, u := range req.UserIDs {
		editors[i] = identity.UserID(u)
	}
	if err := v.playlists.SetEditors(ctx, actor.UserID(), req.PlaylistID, editors); err != nil {
		return ops.SetPlaylistEditorsResponse{}, refusal(err, "no playlist of yours has that playlist_id")
	}
	return ops.SetPlaylistEditorsResponse{}, nil
}

// LeavePlaylist implements [ops.Playlists].
func (v *Service) LeavePlaylist(ctx context.Context, actor identity.Actor, req ops.LeavePlaylistRequest) (ops.LeavePlaylistResponse, error) {
	if err := v.playlists.Leave(ctx, actor.UserID(), req.PlaylistID); err != nil {
		return ops.LeavePlaylistResponse{}, refusal(err, "no playlist shared with you has that playlist_id")
	}
	return ops.LeavePlaylistResponse{}, nil
}

// refusal maps a playlist service's refusal to its answer, wrapped
// around err so the log keeps the cause. A playlist the caller cannot
// see and one they may not change answer alike, with notFound as the
// reason. An error no case names answers internal.
func refusal(err error, notFound string) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, playlist.ErrNotFound), errors.Is(err, playlist.ErrNotOwner), errors.Is(err, playlist.ErrNotEditor):
		answer = ops.NewError(ops.CodeNotFound, notFound)
	case errors.Is(err, playlist.ErrNotMember):
		answer = ops.NewError(ops.CodeInvalidRequest, "a user_id names no other member").WithDetail(ops.DetailUnknownMember)
	case errors.Is(err, store.ErrWriteBusy), errors.Is(err, context.DeadlineExceeded):
		answer = ops.NewError(ops.CodeUnavailable, "the server is busy; try again").WithDetail(ops.DetailBusy)
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
