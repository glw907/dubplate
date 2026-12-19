package ops

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
)

// OpServedVolume reads the audio the server sent in the last 24 hours,
// for an admin (record 0087).
const OpServedVolume Op = "served_volume"

// A ServedVolumeRequest reads served volume. It carries no fields.
type ServedVolumeRequest struct{}

// A VolumeRow is what one member's app password, or one share, sent in
// the last 24 whole hours. Exactly one of AppPasswordID and ShareID is
// set. AppPasswordName is the app password's name, kept after its
// removal, and empty for a share. Bytes is rounded up to a multiple of
// 10 MB, too coarse to match one song's size. Tracks counts distinct
// tracks sent from their first byte, an album's zip counting each of its
// tracks, rounded up to a multiple of 25, too coarse to match one
// album's length. A row names no track, album, or time.
type VolumeRow struct {
	UserID          id.ID  `json:"user_id"`
	Username        string `json:"username"`
	DisplayName     string `json:"display_name"`
	AppPasswordID   *id.ID `json:"app_password_id"`
	AppPasswordName string `json:"app_password_name"`
	ShareID         *id.ID `json:"share_id"`
	Bytes           int64  `json:"bytes"`
	Tracks          int    `json:"tracks"`
}

// A ServedVolumeResponse carries a row for each app password or share
// that sent bytes in the last 24 whole hours, by username and then name,
// and WeekStreams, the songs streamed or downloaded from their first
// byte to anyone in the last 7 days of whole hours: the only count the
// week has, a total for everyone. An album's zip adds no stream. Both
// windows end at the start of the current hour, so a reading moves once
// an hour at most.
type ServedVolumeResponse struct {
	Rows        []VolumeRow `json:"rows"`
	WeekStreams int         `json:"week_streams"`
}

// Volume is what an admin reads served volume through.
type Volume interface {
	// ServedVolume reads the last 24 hours' totals and the week's
	// streams.
	ServedVolume(ctx context.Context, actor identity.Actor, req ServedVolumeRequest) (ServedVolumeResponse, error)
}
