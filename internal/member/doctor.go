package member

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/doctor"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// usersVersion is the lowest store version holding the users table
// (0003_catalog.sql).
const usersVersion = 3

// The two warnings the admin email row can carry. The environment only
// seeds the first admin; the roster alone decides who is one. A removed
// member and an address no member holds share the first warning, since
// one action fixes both: member add with --admin reactivates a removed
// row, and the variable may instead name a live admin. Member add
// refuses a live address, so no verb promotes a live non-admin, and the
// only action left is to name a live admin.
const (
	adminEmailNotMember = "warning: this address is not a live member; run dubplate-server member add <address> --admin, or set " + config.AdminEmailKey + " to a live admin"
	adminEmailNotAdmin  = "warning: this address is a live member without the admin flag; set " + config.AdminEmailKey + " to a live admin"
)

// standing is where one address stands in the roster.
type standing int

const (
	// standingNotRead is the zero value: no address was named, or the
	// store holds no users table to look it up in.
	standingNotRead standing = iota

	// standingNone is an address no users row holds.
	standingNone

	// standingRemoved is an address whose row is tombstoned, whatever
	// its admin flag.
	standingRemoved

	// standingMember is an address held by a live member without the
	// admin flag.
	standingMember

	// standingAdmin is an address held by a live admin.
	standingAdmin
)

// Facts are the roster facts a store inspection reads for the doctor
// command: the live member and admin counts, where one address stands,
// and every username that is another row's address.
type Facts struct {
	members, admins int
	standing        standing
	crossings       []crossing
}

// A crossing is one users row whose username equals another row's
// address, compared case-insensitively, live or tombstoned: the stored
// form of what the roster refuses on write with [ErrDuplicatePrincipal].
type crossing struct {
	// username and address are the holder's username and address.
	username, address string
	// owner is the username of the row whose address the username is.
	owner string
}

// Reader returns the [store.Reader] that fills f from the users table,
// looking up the standing of the address environ names as the admin
// email. An unset or unparseable address names no one, so the reader
// looks none up.
func (f *Facts) Reader(environ []string) store.Reader {
	value, _ := config.Lookup(environ, config.AdminEmailKey)
	address, _ := identity.NormalizeAddress(value)
	return func(ctx context.Context, q store.Querier, version int) error {
		if version < usersVersion {
			return nil
		}
		err := q.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(admin), 0) FROM users WHERE tombstoned_at IS NULL`).
			Scan(&f.members, &f.admins)
		if err != nil {
			return fmt.Errorf("count members: %w", err)
		}
		if err := f.readCrossings(ctx, q); err != nil {
			return err
		}
		if address == "" {
			return nil
		}
		var admin, removed bool
		err = q.QueryRowContext(ctx, `SELECT admin, tombstoned_at IS NOT NULL FROM users WHERE address = ?`, address).
			Scan(&admin, &removed)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			f.standing = standingNone
		case err != nil:
			return fmt.Errorf("read the admin address's standing: %w", err)
		case removed:
			f.standing = standingRemoved
		case admin:
			f.standing = standingAdmin
		default:
			f.standing = standingMember
		}
		return nil
	}
}

// readCrossings fills f.crossings with every users row whose username
// is another row's address, ordered by the holder's username.
func (f *Facts) readCrossings(ctx context.Context, q store.Querier) error {
	rows, err := q.QueryContext(ctx, `SELECT holder.username, holder.address, owner.username
		FROM users AS holder JOIN users AS owner
		ON holder.username = owner.address COLLATE NOCASE AND holder.id != owner.id
		ORDER BY holder.username, owner.username`)
	if err != nil {
		return fmt.Errorf("read the usernames that are addresses: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var c crossing
		if err := rows.Scan(&c.username, &c.address, &c.owner); err != nil {
			return fmt.Errorf("read the usernames that are addresses: %w", err)
		}
		f.crossings = append(f.crossings, c)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("read the usernames that are addresses: %w", err)
	}
	return nil
}

// The names of the rows DoctorRows reports: the members the store
// holds, and the usernames that are another member's address.
const (
	membersRowName   = "members"
	usernamesRowName = "usernames"
)

// crossingsRemedy closes a failed usernames row with the one fix the
// roster's verbs allow, since no verb renames a member.
const crossingsRemedy = "remove the member who holds it and add them back under another username"

// DoctorRows renders the members and usernames rows from report and the
// roster facts f its inspection read. Each row checks the report's
// StoreVersion before Facts: a version 1 store carries no facts, while a
// version 2 store carries facts without the users table. A store the
// store row cannot vouch for reads "not read". The members row fails
// only for a store that holds the users table and no live admin, since
// nobody could then add a member through the page. The usernames row
// fails for a store holding a username that is another member's
// address, naming both members' usernames, since an audit record names
// a member by username and would read as the other's address.
func DoctorRows(report store.Report, f Facts) []doctor.Row {
	members := doctor.Row{Name: membersRowName}
	members.Status, members.Failed = membersStatus(report, f)
	usernames := doctor.Row{Name: usernamesRowName}
	usernames.Status, usernames.Failed = usernamesStatus(report, f)
	return []doctor.Row{members, usernames}
}

// unreadStatus is a roster row's status when the inspection behind r
// cannot speak for the users table, and unread reports whether it
// cannot. absent is the row's status before any store exists, and noun
// names what the row reports.
func unreadStatus(r store.Report, absent, noun string) (status string, unread bool) {
	switch {
	case r.State == store.StateAbsent:
		return absent, true
	case !r.State.Vouches():
		return "not read", true
	case r.StoreVersion < usersVersion:
		return fmt.Sprintf("%s not recorded before store version %d", noun, usersVersion), true
	case r.Facts == nil:
		return "not read", true
	}
	return "", false
}

func usernamesStatus(r store.Report, f Facts) (status string, failed bool) {
	if status, unread := unreadStatus(r, "no store yet", "usernames"); unread {
		return status, false
	}
	if len(f.crossings) == 0 {
		return "no username is another member's address", false
	}
	var parts []string
	for _, c := range f.crossings {
		parts = append(parts, fmt.Sprintf("username %q, held by %q, is the address of member %q", c.username, c.address, c.owner))
	}
	return strings.Join(parts, "; ") + "; " + crossingsRemedy, true
}

func membersStatus(r store.Report, f Facts) (status string, failed bool) {
	if status, unread := unreadStatus(r, "no store yet; start serve, then member add --admin", "members"); unread {
		return status, false
	}
	switch {
	case f.members == 0:
		return "no members; run dubplate-server member add --admin", true
	case f.admins == 0:
		return fmt.Sprintf("members: %d, admins: 0; run dubplate-server member add --admin", f.members), true
	}
	return fmt.Sprintf("members: %d, admins: %d", f.members, f.admins), false
}

// RefineAdminEmail refines row, one of the config wall's rows, from
// report and the roster facts f its inspection read, and returns any
// other row unchanged. The admin email row's status stands unless it
// is "ok". An "ok" stays when the store cannot speak for the roster
// (not vouched for, absent, older than the users table)
// and when the roster holds no live member, which the members row
// already fails. Otherwise the address's standing decides: a live
// admin is "ok", and any other standing is a warning in the row's
// status, which never fails doctor.
func RefineAdminEmail(row doctor.Row, report store.Report, f Facts) doctor.Row {
	if row.Name == config.AdminEmailKey {
		row.Status = adminEmailStatus(row.Status, report, f)
	}
	return row
}

func adminEmailStatus(wall string, report store.Report, f Facts) string {
	switch {
	case wall != "ok", !report.State.Vouches():
		return wall
	case report.Facts == nil, report.StoreVersion < usersVersion, f.members == 0:
		return wall
	}
	switch f.standing {
	case standingNone, standingRemoved:
		return adminEmailNotMember
	case standingMember:
		return adminEmailNotAdmin
	}
	return wall
}
