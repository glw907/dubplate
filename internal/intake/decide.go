package intake

import (
	"context"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	roster "github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/queue"
	"github.com/glw907/dubplate/internal/store"
)

// An askMove writes an admin's decision on an ask, at at in Unix
// microseconds: the submission's move and the ask's row together.
type askMove func(ctx context.Context, tx *store.Tx, at int64) error

// decideAsk makes admin's move on asked submission sub, in one Update
// that first checks that admin still is one and that the ask still
// waits: checking a release can take seconds, and either may change.
func (s *submissions) decideAsk(ctx context.Context, sub id.ID, admin identity.UserID, move askMove) error {
	err := s.update(ctx, func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := roster.CheckAdmin(ctx, tx, admin); err != nil {
			return err
		}
		if err := askWaits(ctx, tx, sub); err != nil {
			return err
		}
		return move(ctx, tx, at)
	})
	if err != nil {
		return err
	}
	// Only a named release leaves the worker something to do, and a poke
	// with nothing to do costs one empty read.
	s.poke()
	return nil
}

// releaseAsk hands sub to the probe under the release admin named. Its
// ask stays open until the probe takes the release or drops it.
func releaseAsk(sub id.ID, admin identity.UserID, r ops.Release) askMove {
	return func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := matchAgainst(ctx, tx, sub, at, r, stateAsked); err != nil {
			return err
		}
		return queue.NameRelease(ctx, tx, sub, admin, at)
	}
}

// unlistAsk puts sub in the unlisted collection under form's names. The
// ask closes as unlisted even where accept finds a twin.
func (s *submissions) unlistAsk(sub id.ID, admin identity.UserID, form entered) askMove {
	return func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := s.acceptUnlisted(ctx, tx, sub, at, form, stateAsked); err != nil {
			return err
		}
		return queue.DecideAsk(ctx, tx, sub, admin, queue.AskUnlisted, "", at)
	}
}

// endAsk moves sub to the state its outcome gives, with admin's answer
// to the uploader.
func endAsk(sub id.ID, admin identity.UserID, to state, outcome queue.AskOutcome, answer string) askMove {
	return func(ctx context.Context, tx *store.Tx, at int64) error {
		if err := move(ctx, tx, sub, at, to, "", stateAsked); err != nil {
			return err
		}
		return queue.DecideAsk(ctx, tx, sub, admin, outcome, answer, at)
	}
}
