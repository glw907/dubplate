package fsys

import (
	"fmt"
	"os/user"
	"strconv"
)

// OwnerName resolves uid to a username, falling back to "uid:<n>" when
// the uid has no passwd entry, the shape [user.LookupId] documents for
// its UnknownUserIdError.
func OwnerName(uid uint32) string {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return fmt.Sprintf("uid:%d", uid)
	}
	return u.Username
}
