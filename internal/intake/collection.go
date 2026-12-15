package intake

import (
	"context"
	"errors"
	"log/slog"

	"github.com/glw907/dubplate/internal/catalog"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
)

// An intakeRoute names one of the two collections the catalog keeps for
// intake.
type intakeRoute = catalog.Route

const (
	routeDefault  = catalog.RouteDefault
	routeUnlisted = catalog.RouteUnlisted
)

// routeCollection returns the id of the collection holding route, as
// [catalog.RouteCollection] finds or creates it. With no live admin it
// logs and returns an [ops.CodeInternal] error.
func routeCollection(ctx context.Context, tx *store.Tx, log *slog.Logger, route intakeRoute,
	earliestAdmin func(context.Context, *store.Tx) (identity.UserID, bool, error)) (id.ID, error) {
	coll, err := catalog.RouteCollection(ctx, tx, route, earliestAdmin)
	if errors.Is(err, catalog.ErrNoAdmin) {
		log.ErrorContext(ctx, "intake: no live admin to own the collection", "route", route)
		return id.ID{}, ops.NewError(ops.CodeInternal, err.Error())
	}
	return coll, err
}
