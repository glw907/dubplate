// Package catalog is the owner of the library's rows. Today it writes the
// collections intake routes albums into, and it holds the reads the backup
// makes of tracks. Intake still reads collections itself. Each write this
// package adds takes the caller's transaction.
package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/fsys"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/store"
)

// A Route names one of the two collections the server writes for intake.
type Route string

const (
	// RouteDefault is the main route, where a matched album lands.
	RouteDefault Route = "default"
	// RouteUnlisted is the route for music MusicBrainz cannot place, and
	// for separate tracks.
	RouteUnlisted Route = "unlisted"
)

// routeNames is the name each route's collection carries.
var routeNames = map[Route]string{
	RouteDefault:  "Library",
	RouteUnlisted: "Unlisted music",
}

// ErrNoAdmin reports that no live admin exists to own a new route
// collection, which cannot happen after bootstrap. Its message, as
// [RouteCollection] wraps it, names the collection.
var ErrNoAdmin = errors.New("no live admin")

var errNestedRoot = errors.New("collection root nests with an existing root")

// RouteCollection returns the id of the collection holding route, creating
// it in tx when none does. A new collection is group-visible, written by
// the server, and owned by the admin earliestAdmin names; its root is the
// lowercase hex of its id, so no two collections' roots nest. With no live
// admin it returns an error wrapping [ErrNoAdmin].
func RouteCollection(ctx context.Context, tx *store.Tx, route Route,
	earliestAdmin func(context.Context, *store.Tx) (identity.UserID, bool, error)) (id.ID, error) {
	var coll id.ID
	err := tx.QueryRow(ctx, `SELECT id FROM collections WHERE intake_route = ?`, string(route)).Scan(&coll)
	if err == nil {
		return coll, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return id.ID{}, fmt.Errorf("find %s collection: %w", route, err)
	}

	owner, found, err := earliestAdmin(ctx, tx)
	if err != nil {
		return id.ID{}, fmt.Errorf("find collection owner: %w", err)
	}
	if !found {
		return id.ID{}, fmt.Errorf("%w to own the %s collection", ErrNoAdmin, routeNames[route])
	}

	coll = id.New()
	root := []byte(coll.String())
	if !fsys.ValidPath(string(root)) {
		return id.ID{}, fmt.Errorf("collection root %q is not a valid path", root)
	}
	if err := checkNoNesting(ctx, tx, root); err != nil {
		return id.ID{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO collections (id, name, root_path, user_id, visibility, writer, intake_route)
		VALUES (?, ?, ?, ?, 'group', 'server', ?)`, coll, routeNames[route], root, owner, string(route))
	if err != nil {
		return id.ID{}, fmt.Errorf("create %s collection: %w", route, err)
	}
	return coll, nil
}

// checkNoNesting returns [errNestedRoot] when root equals, sits inside, or
// holds an existing collection's root, comparing whole path components.
func checkNoNesting(ctx context.Context, tx *store.Tx, root []byte) error {
	rows, err := tx.Query(ctx, `SELECT root_path FROM collections`)
	if err != nil {
		return fmt.Errorf("read collection roots: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var existing []byte
		if err := rows.Scan(&existing); err != nil {
			return fmt.Errorf("read collection root: %w", err)
		}
		if within(root, existing) || within(existing, root) {
			return fmt.Errorf("%w: %q and %q", errNestedRoot, root, existing)
		}
	}
	return rows.Close()
}

// within reports whether path equals dir or sits beneath it.
func within(path, dir []byte) bool {
	return bytes.Equal(path, dir) || bytes.HasPrefix(path, append(bytes.Clone(dir), '/'))
}
