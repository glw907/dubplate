package plays

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// writeWait bounds each write, the wait for the store's one writer
// included.
const writeWait = 10 * time.Second

// maxPlayer bounds a player's name, in runes: a longer one is cut.
const maxPlayer = 64

// Config is what [New] builds a [Service] from. Both fields must be set.
type Config struct {
	Store *store.Handle
	Now   func() time.Time
}

// A Service keeps the plays and the now-playing rows in its store. Every
// method takes the signed-in member as the caller, and each write the
// app password they signed in with, and reads or writes only the
// caller's rows. It is safe for concurrent use.
type Service struct {
	cfg Config
}

// New returns the service over cfg's store.
func New(cfg Config) *Service {
	return &Service{cfg: cfg}
}

// A Play is one song a member listened to, at the time they report.
type Play struct {
	Track id.ID
	At    time.Time
}

// Record keeps plays as the member's, through their app password, all
// in one transaction or none. The caller checks the member can see each
// track.
func (s *Service) Record(ctx context.Context, member identity.UserID, appPassword id.ID, plays []Play) error {
	reported := s.cfg.Now().UnixMicro()
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		for _, p := range plays {
			if _, err := tx.Exec(ctx, `INSERT INTO plays (id, user_id, track_id, credential_id, played_at, reported_at)
				VALUES (?, ?, ?, ?, ?, ?)`, id.New(), member, p.Track, appPassword, p.At.UnixMicro(), reported); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("record %d plays: %w", len(plays), err)
	}
	return nil
}

// Report makes track what the member's app password is playing now, on
// the player the client names, replacing what it reported before. The
// caller checks the member can see track.
func (s *Service) Report(ctx context.Context, member identity.UserID, appPassword, track id.ID, player string) error {
	err := s.write(ctx, func(ctx context.Context, tx *store.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO now_playing (credential_id, user_id, track_id, player, reported_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (credential_id) DO UPDATE SET track_id = excluded.track_id,
				player = excluded.player, reported_at = excluded.reported_at`,
			appPassword, member, track, cleanPlayer(player), s.cfg.Now().UnixMicro())
		return err
	})
	if err != nil {
		return fmt.Errorf("report now playing: %w", err)
	}
	return nil
}

// A Playing is one of a member's app passwords and the song it last
// reported.
type Playing struct {
	Track    id.ID
	Player   string
	Reported time.Time
}

// NowPlaying returns the member's own now-playing rows, newest report
// first. The caller drops a row whose song has run out since its report,
// which only the song's duration tells.
func (s *Service) NowPlaying(ctx context.Context, member identity.UserID) ([]Playing, error) {
	list, err := store.QueryAll(ctx, s.cfg.Store, func(rows *sql.Rows) (Playing, error) {
		var p Playing
		var reported int64
		err := rows.Scan(&p.Track, &p.Player, &reported)
		p.Reported = store.TimeFromMicros(reported)
		return p, err
	}, `SELECT track_id, player, reported_at FROM now_playing WHERE user_id = ?
		ORDER BY reported_at DESC, credential_id`, member)
	if err != nil {
		return nil, fmt.Errorf("read now playing: %w", err)
	}
	return list, nil
}

// write runs fn in one write transaction, bounded by writeWait.
func (s *Service) write(ctx context.Context, fn func(ctx context.Context, tx *store.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.cfg.Store.Update(ctx, fn)
}

// cleanPlayer is a client's name as a now-playing row keeps it: valid
// UTF-8, trimmed, with no control or bidirectional formatting character,
// cut to maxPlayer runes.
func cleanPlayer(s string) string {
	kept := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))))
	return string(kept[:min(len(kept), maxPlayer)])
}
