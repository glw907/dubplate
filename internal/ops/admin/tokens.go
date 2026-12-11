package admin

import (
	"context"
	"errors"
	"fmt"

	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/tokens"
)

// ListSourceTokens answers whether each source that takes a token has
// one saved, and whether actor's sign-in passes the re-authentication
// gate now. A gate that refuses answers fresh false; a window that
// cannot be read fails the call, as it fails a gated write.
func (s *Service) ListSourceTokens(ctx context.Context, actor identity.Actor, _ ops.ListSourceTokensRequest) (ops.ListSourceTokensResponse, error) {
	fresh := true
	if err := s.requireFresh(ctx, actor); err != nil {
		if _, refused := errors.AsType[*ops.Error](err); !refused {
			return ops.ListSourceTokensResponse{}, err
		}
		fresh = false
	}
	list := []ops.SourceToken{}
	for _, name := range tokens.Sources() {
		_, set, err := s.tokens.Mode(name)
		if err != nil {
			return ops.ListSourceTokensResponse{}, fmt.Errorf("read the %s token's state: %w", name, err)
		}
		list = append(list, ops.SourceToken{Source: name, Set: set})
	}
	return ops.ListSourceTokensResponse{Fresh: fresh, Tokens: list}, nil
}

// SetSourceToken saves a source's values behind the re-authentication
// gate. The service is asked first, outside any lock, and the file is
// written only on its yes, inside a store transaction that checks actor
// is still an admin, so a demotion that committed while the check ran
// still refuses the write. The transaction writes no row: a token lives
// in its file alone.
func (s *Service) SetSourceToken(ctx context.Context, actor identity.Actor, req ops.SetSourceTokenRequest) (ops.SetSourceTokenResponse, error) {
	if err := s.requireFresh(ctx, actor); err != nil {
		return ops.SetSourceTokenResponse{}, err
	}
	if err := s.tokens.Check(ctx, req.Source, req.Values); err != nil {
		return ops.SetSourceTokenResponse{}, tokenRefusal(err)
	}
	if err := s.asAdmin(ctx, actor, func() error { return s.tokens.Write(req.Source, req.Values) }); err != nil {
		return ops.SetSourceTokenResponse{}, err
	}
	s.cfg.Logger.Info("source token saved", "source", req.Source, "actor", actor.String())
	return ops.SetSourceTokenResponse{Source: req.Source, Set: true}, nil
}

// ClearSourceToken removes a source's token behind the
// re-authentication gate, inside the same admin check as a save.
func (s *Service) ClearSourceToken(ctx context.Context, actor identity.Actor, req ops.ClearSourceTokenRequest) (ops.ClearSourceTokenResponse, error) {
	if err := s.requireFresh(ctx, actor); err != nil {
		return ops.ClearSourceTokenResponse{}, err
	}
	if err := s.asAdmin(ctx, actor, func() error { return s.tokens.Clear(req.Source) }); err != nil {
		return ops.ClearSourceTokenResponse{}, err
	}
	s.cfg.Logger.Info("source token cleared", "source", req.Source, "actor", actor.String())
	return ops.ClearSourceTokenResponse{Source: req.Source, Set: false}, nil
}

// asAdmin runs change under the store's write lock once actor is
// confirmed a live admin there, bounded as every admin write is.
func (s *Service) asAdmin(ctx context.Context, actor identity.Actor, change func() error) error {
	return bounded(ctx, func(ctx context.Context) error {
		return s.cfg.Store.Update(ctx, func(ctx context.Context, tx *store.Tx) error {
			if err := member.CheckAdmin(ctx, tx, actor.UserID()); err != nil {
				return err
			}
			if err := change(); err != nil {
				return tokenRefusal(err)
			}
			return nil
		})
	})
}

// tokenRefusal maps a tokens refusal to the operation's answer. The
// reasons are fixed text: none quotes the source or a value, which an
// admin may have pasted into the wrong field.
func tokenRefusal(err error) error {
	var answer *ops.Error
	switch {
	case errors.Is(err, tokens.ErrUnknownSource):
		answer = ops.NewError(ops.CodeInvalidRequest, "no picture source by that name takes a token")
	case errors.Is(err, tokens.ErrInvalidValues):
		answer = ops.NewError(ops.CodeInvalidRequest, "the values do not have the shape the source takes")
	case errors.Is(err, tokens.ErrRefused):
		answer = ops.NewError(ops.CodeInvalidRequest, "the service refused the values")
	case errors.Is(err, tokens.ErrUnavailable):
		answer = ops.NewError(ops.CodeUnavailable, "the service did not answer; try again")
	default:
		return err
	}
	return fmt.Errorf("%w: %w", answer, err)
}
