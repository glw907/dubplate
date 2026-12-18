package store

import (
	"context"
	"testing"
)

// TestSchemaAppPasswordColumns proves migration 0016's checks over its
// fixture's live app password 7171... and removed one 7272...: a live
// row must carry a sealed secret and a lookup of their lengths, a
// removed row must carry neither, a name is 1 to 64 characters, a use's
// day is a date, and a cap is 0 to 1000.
//
// Mutation: the revoked_at pairing check on secret is dropped (a removed
// row keeping its secret is stored).
func TestSchemaAppPasswordColumns(t *testing.T) {
	const (
		live    = "x'71717171717171717171717171717171'"
		removed = "x'72727272727272727272727272727272'"
		member  = "x'a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1a1'"
	)
	tests := []struct {
		name, stmt string
		ok         bool
	}{
		{"a removal that clears the secret and lookup", `UPDATE app_passwords SET revoked_at = 1, secret = NULL, lookup = NULL WHERE id = ` + live, true},
		{"a removal that keeps the secret", `UPDATE app_passwords SET revoked_at = 1, lookup = NULL WHERE id = ` + live, false},
		{"a removal that keeps the lookup", `UPDATE app_passwords SET revoked_at = 1, secret = NULL WHERE id = ` + live, false},
		{"a live row with no secret", `UPDATE app_passwords SET secret = NULL WHERE id = ` + live, false},
		{"a removed row given a secret", `UPDATE app_passwords SET secret = zeroblob(52) WHERE id = ` + removed, false},
		{"a secret of the wrong length", `UPDATE app_passwords SET secret = zeroblob(51) WHERE id = ` + live, false},
		{"a lookup of the wrong length", `UPDATE app_passwords SET lookup = zeroblob(31) WHERE id = ` + live, false},
		{"a key id of the wrong length", `UPDATE app_passwords SET key_id = zeroblob(9) WHERE id = ` + live, false},
		{"an empty name", `UPDATE app_passwords SET name = '' WHERE id = ` + live, false},
		{"a 65-character name", `UPDATE app_passwords SET name = printf('%.65c', 'x') WHERE id = ` + live, false},
		{"a 64-character name", `UPDATE app_passwords SET name = printf('%.64c', 'x') WHERE id = ` + live, true},
		{"a second row with the live lookup", `INSERT INTO app_passwords (id, user_id, name, secret, lookup, key_id, created_at)
			VALUES (x'76767676767676767676767676767676', ` + member + `, 'n', zeroblob(52), x'7474747474747474747474747474747474747474747474747474747474747474', zeroblob(8), 1)`, false},
		{"a use on a day that is no date", `UPDATE app_password_uses SET day = 'today' WHERE id = x'73737373737373737373737373737373'`, false},
		{"a negative cap", `UPDATE app_password_caps SET cap = -1 WHERE user_id = ` + member, false},
		{"a cap of 0", `UPDATE app_password_caps SET cap = 0 WHERE user_id = ` + member, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, h := fullyMigratedStore(t)
			_, err := h.write.ExecContext(context.Background(), tt.stmt)
			if (err == nil) != tt.ok {
				t.Errorf("%s: error = %v, want stored: %v", tt.stmt, err, tt.ok)
			}
		})
	}
}
