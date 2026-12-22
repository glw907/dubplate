package apppass

import (
	"context"
	"fmt"

	"github.com/glw907/dubplate/internal/store"
)

// passwordsVersion is the lowest store version holding the
// app_passwords table (0016_app_passwords.sql).
const passwordsVersion = 16

// Facts are what a store inspection reads for the doctor command: how
// many app passwords can sign in, by the id of the [Key] each is sealed
// under.
type Facts struct {
	live map[[8]byte]int
}

// Reader returns the [store.Reader] that fills f from the app_passwords
// table. A removed member's app passwords sign nothing in, so none is
// counted.
func (f *Facts) Reader() store.Reader {
	return func(ctx context.Context, q store.Querier, version int) error {
		if version < passwordsVersion {
			return nil
		}
		rows, err := q.QueryContext(ctx, `SELECT p.key_id, count(*)
			FROM app_passwords p JOIN users u ON u.id = p.user_id
			WHERE p.revoked_at IS NULL AND u.tombstoned_at IS NULL GROUP BY p.key_id`)
		if err != nil {
			return fmt.Errorf("count the app passwords by key: %w", err)
		}
		defer func() { _ = rows.Close() }()
		f.live = make(map[[8]byte]int)
		for rows.Next() {
			var keyID []byte
			var n int
			if err := rows.Scan(&keyID, &n); err != nil {
				return fmt.Errorf("scan an app password key's count: %w", err)
			}
			// The table's CHECK holds key_id to 8 bytes.
			f.live[[8]byte(keyID)] = n
		}
		return rows.Err()
	}
}
