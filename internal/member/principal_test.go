package member

import (
	"bytes"
	"errors"
	"log/slog"
	"slices"
	"testing"

	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// emailNamed is a live member whose username is shaped like an address,
// which usernamePattern admits. Its mixed case makes a case-sensitive
// compare miss an address that matches it once folded.
var emailNamed = userRow{id: aliceID, address: "erin@example.com", displayName: "Erin", username: "Carol@Example.com", createdAt: 80}

// goneRow is a tombstoned member, so a re-add of its address rewrites
// its username: the roster's one way to rename a member.
var goneRow = userRow{id: goneID, address: "gone@example.com", displayName: "Gone", username: "gone", tombstoned: true, createdAt: 50}

// goneAddressed is a tombstoned member whose address another row's
// username may name, so the check is shown to read tombstoned rows.
var goneAddressed = userRow{id: formerID, address: "former@example.com", displayName: "Former", username: "former", tombstoned: true, createdAt: 60}

// TestDuplicatePrincipal proves the roster refuses every write that
// would leave one member's username equal to another member's address,
// ignoring case, with ErrDuplicatePrincipal, and that a username equal
// to the member's own address passes. The roster has three write shapes
// that can make the collision: a new member's username (create), a
// re-add that gives a tombstoned row a new username (rename), and a new
// member's address meeting another row's username (the address side).
// Each runs once as the other row holds the text and once with its case
// changed. Fixture state: liveAdmin, emailNamed, goneRow, and
// goneAddressed, so each refusal meets a populated table and a refused
// write is shown to change no row.
func TestDuplicatePrincipal(t *testing.T) {
	rows := []userRow{liveAdmin, emailNamed, goneRow, goneAddressed}
	tests := []struct {
		name      string
		candidate Member
		refused   bool
	}{
		{name: "create: a username equal to a live member's address", candidate: Member{Address: "new@example.com", DisplayName: "New", Username: "admin@example.com"}, refused: true},
		{name: "create: the same username, its case changed", candidate: Member{Address: "new@example.com", DisplayName: "New", Username: "ADMIN@Example.COM"}, refused: true},
		{name: "create: a username equal to a removed member's address", candidate: Member{Address: "new@example.com", DisplayName: "New", Username: "Former@example.com"}, refused: true},
		{name: "rename: a re-add under another member's address", candidate: Member{Address: "gone@example.com", DisplayName: "Gone", Username: "admin@example.com"}, refused: true},
		{name: "rename: the same re-add, its case changed", candidate: Member{Address: "gone@example.com", DisplayName: "Gone", Username: "Admin@EXAMPLE.com"}, refused: true},
		{name: "address: a new address equal to a member's username", candidate: Member{Address: "carol@example.com", DisplayName: "Carol", Username: "carol"}, refused: true},
		{name: "address: the same address, its case changed", candidate: Member{Address: "CAROL@EXAMPLE.COM", DisplayName: "Carol", Username: "carol"}, refused: true},
		{name: "create: a username equal to the member's own address", candidate: Member{Address: "new@example.com", DisplayName: "New", Username: "New@Example.com"}},
		{name: "rename: a re-add under the member's own address", candidate: Member{Address: "gone@example.com", DisplayName: "Gone", Username: "GONE@example.com"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newUsersStore(t)
			insertUsers(t, h, rows...)
			before := dumpUsers(t, h)
			var logBuf bytes.Buffer
			roster := NewRoster(h, newRecordingRevoker(), fixedNow(rosterNow), slog.New(slog.NewJSONHandler(&logBuf, nil)))

			_, err := roster.AddMember(writeCtx(t), tt.candidate, adminActor)
			if !tt.refused {
				if err != nil {
					t.Fatalf("AddMember(%+v) error = %v, want nil", tt.candidate, err)
				}
				return
			}
			if !errors.Is(err, ErrDuplicatePrincipal) {
				t.Fatalf("AddMember(%+v) error = %v, want ErrDuplicatePrincipal", tt.candidate, err)
			}
			if after := dumpUsers(t, h); after != before {
				t.Errorf("a refused add changed the users table:\nbefore %s\nafter  %s", before, after)
			}
			if logBuf.Len() != 0 {
				t.Errorf("a refused add logged an audit record: %q", logBuf.String())
			}
		})
	}
}

// TestDuplicatePrincipalAtLoad proves a store inspection reads every
// stored collision, the roster's write rule bypassed by a direct insert,
// and that doctor's usernames row then fails naming both usernames: the
// one that is an address, and the username of the member whose address
// it is. Fixture states: no collision, a live pair with the case
// changed, and a tombstoned address owner beside a second live pair.
func TestDuplicatePrincipalAtLoad(t *testing.T) {
	bob := userRow{id: plainID, address: "bob@example.com", displayName: "Bob", username: "ADMIN@example.com", createdAt: 90}
	dave := userRow{id: identity.UserID{0xda, 0x7e}, address: "dave@example.com", displayName: "Dave", username: "former@example.com", createdAt: 95}
	tests := []struct {
		name   string
		rows   []userRow
		want   string
		failed bool
	}{
		{
			name: "no username is another member's address",
			rows: []userRow{liveAdmin, emailNamed, goneAddressed},
			want: "no username is another member's address",
		},
		{
			name:   "a live member's username is another's address, its case changed",
			rows:   []userRow{liveAdmin, bob},
			want:   `username "ADMIN@example.com", held by "bob@example.com", is the address of member "groupadmin"; remove the member who holds it and add them back under another username`,
			failed: true,
		},
		{
			name: "two collisions, one on a removed member's address",
			rows: []userRow{liveAdmin, bob, goneAddressed, dave},
			want: `username "ADMIN@example.com", held by "bob@example.com", is the address of member "groupadmin"; ` +
				`username "former@example.com", held by "dave@example.com", is the address of member "former"; ` +
				`remove the member who holds it and add them back under another username`,
			failed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			facts := inspectRoster(t, tt.rows, func(f *Facts) store.Reader { return f.Reader(nil) })
			rows := DoctorRows(read(store.StateCurrent), facts)
			i := slices.IndexFunc(rows, func(r doctor.Row) bool { return r.Name == "usernames" })
			if i < 0 {
				t.Fatalf("DoctorRows() = %+v, want a usernames row", rows)
			}
			want := doctor.Row{Name: "usernames", Status: tt.want, Failed: tt.failed}
			if rows[i] != want {
				t.Errorf("usernames row = %+v, want %+v", rows[i], want)
			}
		})
	}
}
