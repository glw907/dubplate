package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/config"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/store"
	"github.com/glw907/dubplate/internal/subsonic"
)

// wirePlayback builds the music API's one server and mounts it as the
// rest subtree, so a music app's server address is the public URL. It
// reads no session: the server authenticates each request by its own
// parameters (record 0085).
func wirePlayback(routes registrar, h *store.Handle, cfg *config.Config, prefix serve.Prefix,
	send func(ctx context.Context, to, subject, body string) error, clientIP func(*http.Request) string, logger *slog.Logger) {
	routes.Register(subsonic.RouteName, subsonic.New(subsonic.Config{
		Prefix:        prefix.String(),
		Version:       version,
		Store:         h,
		LibraryRoot:   cfg.LibraryRoot,
		StateDir:      cfg.StateDir,
		Send:          send,
		Now:           time.Now,
		ClientIP:      clientIP,
		Authenticator: subsonic.NoAppPasswords{},
		Logger:        logger,
	}))
}
