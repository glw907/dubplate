package fsys

import (
	"os/user"
	"strconv"
	"testing"
)

func TestOwnerName(t *testing.T) {
	cur, err := user.Current()
	if err != nil {
		t.Skipf("no current user info: %v", err)
	}
	uid, err := strconv.Atoi(cur.Uid)
	if err != nil {
		t.Fatal(err)
	}

	got := OwnerName(uint32(uid))
	if got != cur.Username {
		t.Errorf("OwnerName(%d) = %q, want %q", uid, got, cur.Username)
	}
}

func TestOwnerNameUnknownUID(t *testing.T) {
	const unknownUID = 4294967294 // near uint32's top; no passwd entry
	got := OwnerName(unknownUID)
	want := "uid:4294967294"
	if got != want {
		t.Errorf("OwnerName(%d) = %q, want %q", unknownUID, got, want)
	}
}
