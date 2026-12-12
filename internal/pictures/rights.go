package pictures

import "github.com/glw907/dubplate/internal/identity"

// canChange reports whether actor may change a picture whose row names
// owner, its first carrier's member, or nil for a row no member brought
// in. An admin may change any picture, and a member one whose row names
// them (record 0066). This is the one check: every operation that reads
// or changes a picture asks it.
func canChange(admin bool, actor identity.UserID, owner *identity.UserID) bool {
	return admin || (owner != nil && !actor.IsZero() && *owner == actor)
}
