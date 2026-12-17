package pictures

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/intake"
)

// AdmissionCover reads what the library holds of accepted submission
// sub's cover, for intake's admission (record 0080): whether its first
// walk has ended, which a cover row of its key marks, found or none, and
// the kept picture's stored file and hash. The key is release, a
// matched album's release id, or sub when release is empty.
func (s *Store) AdmissionCover(ctx context.Context, sub id.ID, release string) (intake.Cover, error) {
	key, v := "unlisted_submission_id", any(sub)
	if release != "" {
		key, v = "mb_release_id", release
	}
	var hash []byte
	err := s.h.QueryRow(ctx, `SELECT p.hash FROM covers c LEFT JOIN pictures p ON p.id = c.picture_id
		WHERE c.`+key+` = ?`, v).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return intake.Cover{}, nil
	}
	if err != nil {
		return intake.Cover{}, fmt.Errorf("read the cover of %s: %w", sub, err)
	}
	if hash == nil {
		return intake.Cover{Walked: true}, nil
	}
	return intake.Cover{Walked: true, Path: s.path(hex.EncodeToString(hash)), Hash: hash}, nil
}
