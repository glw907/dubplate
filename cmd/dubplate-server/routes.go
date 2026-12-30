package main

import (
	"errors"
	"net/http"

	"github.com/glw907/dubplate/internal/auth"
	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/ops"
	"github.com/glw907/dubplate/internal/pictures"
	"github.com/glw907/dubplate/internal/serve"
	"github.com/glw907/dubplate/internal/webapp"
)

// The subtree names this package mounts under the owned prefix, beside
// the boundary probe's [serve.ProbeRouteName] and the web app's names
// in webapp.
const (
	requestLinkRouteName = "request-link"
	consumeLinkRouteName = "consume-link"
	signOutRouteName     = "sign-out"

	// The shell hands the api mount the full path, so it cuts
	// <prefix>/api/v1/ itself and answers every other path under api
	// with a JSON 404. That is also why tus cannot live under api.
	apiRouteName = "api"
	tusRouteName = "tus"

	// The stored pictures answer GET outside the API, since a picture
	// is neither JSON nor a write.
	picturesRouteName = "pictures"
)

type registrar interface {
	Register(name string, h http.Handler)
}

// mountRoutes is the registrar every route mounts through, never the
// shell directly, so the route inventory test sees each name.
var mountRoutes = func(s *serve.Shell) registrar { return s }

// registerAuthRoutes mounts the three auth handlers. They apply no
// method check of their own, so each mounts behind [methodOnly].
func registerAuthRoutes(routes registrar, h auth.Handlers) {
	routes.Register(requestLinkRouteName, methodOnly(http.MethodPost, h.RequestLink))
	routes.Register(consumeLinkRouteName, methodOnly(http.MethodPost, h.ConsumeLink))
	routes.Register(signOutRouteName, methodOnly(http.MethodPost, h.SignOut))
}

func registerWebRoutes(routes registrar, wr webapp.Routes) {
	routes.Register(webapp.LoginRouteName, wr.Login)
	routes.Register(webapp.ListenRouteName, wr.Listen)
	routes.Register(webapp.AssetsRouteName, wr.Assets)
	routes.Register(webapp.FontsRouteName, wr.Fonts)
	routes.Register(webapp.FaviconSVGRouteName, wr.Icons)
	routes.Register(webapp.FaviconPNGRouteName, wr.Icons)
	routes.Register(webapp.MarkRouteName, wr.Icons)
	routes.Register(webapp.BrandingRouteName, wr.Branding)
	if wr.OperatorCSS != nil {
		routes.Register(webapp.OperatorCSSRouteName, wr.OperatorCSS)
	}
}

// registerAdminRoutes mounts wr's admin documents behind
// [auth.RequireAdmin], outside the method and path checks, so a
// non-admin meets the gate's 404 whatever the method or path and only
// a verified admin meets a 405. The gate's 404 is wr's not-found
// document, the one an unclaimed path answers.
func registerAdminRoutes(routes registrar, wr webapp.Routes, admin auth.VerifyConfig) {
	admin.NotFound = wr.NotFound
	routes.Register(webapp.MembersRouteName, auth.RequireAdmin(admin, wr.Members))
	routes.Register(webapp.ServerSettingsRouteName, auth.RequireAdmin(admin, wr.ServerSettings))
	routes.Register(webapp.CoversAndPhotosRouteName, auth.RequireAdmin(admin, wr.CoversAndPhotos))
	routes.Register(webapp.SetUpRouteName, auth.RequireAdmin(admin, wr.SetUp))
	routes.Register(webapp.ListeningVolumeRouteName, auth.RequireAdmin(admin, wr.ListeningVolume))
}

// registerMemberRoutes mounts the upload, albums, playlists, waiting, and
// app passwords documents behind [auth.RequireMember], which sends a
// visitor with no session to the sign-in page, and makes the prefix root
// land on the upload page.
// The admin's app passwords list shares the app passwords subtree, so
// its one path goes behind [auth.RequireAdmin] instead, and a
// non-admin meets the gate's 404 there as on every admin document.
func registerMemberRoutes(shell *serve.Shell, routes registrar, wr webapp.Routes, prefix string, cfg auth.VerifyConfig) {
	login := prefix + "/" + webapp.LoginRouteName
	routes.Register(webapp.UploadRouteName, auth.RequireMember(cfg, login, wr.Upload))
	routes.Register(webapp.AlbumsRouteName, auth.RequireMember(cfg, login, wr.Albums))
	routes.Register(webapp.PlaylistsRouteName, auth.RequireMember(cfg, login, wr.Playlists))
	routes.Register(webapp.WaitingRouteName, waitingGate(cfg, login, wr.Waiting))
	admin := cfg
	admin.NotFound = wr.NotFound
	appPasswords := http.NewServeMux()
	appPasswords.Handle(prefix+webapp.AdminAppPasswordsPath, auth.RequireAdmin(admin, wr.AppPasswordsAdmin))
	appPasswords.Handle("/", auth.RequireMember(cfg, login, wr.AppPasswords))
	routes.Register(webapp.AppPasswordsRouteName, appPasswords)
	shell.RedirectRoot(webapp.UploadRouteName)
}

// waitingGate is [auth.RequireMember] for the waiting page, whose
// address may name the item to open. A visitor sent to sign in keeps
// that item: the redirect carries the id, written from the parsed value,
// so no text a request supplies reaches the Location. A query that names
// no single good id redirects to login alone.
func waitingGate(cfg auth.VerifyConfig, login string, next http.Handler) http.Handler {
	bare := auth.RequireMember(cfg, login, next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		opens := r.URL.Query()["open"]
		if len(opens) != 1 {
			bare.ServeHTTP(w, r)
			return
		}
		open, err := id.Parse(opens[0])
		if err != nil || open.IsZero() {
			bare.ServeHTTP(w, r)
			return
		}
		auth.RequireMember(cfg, login+"?open="+open.String(), next).ServeHTTP(w, r)
	})
}

// registerPictureRoutes mounts the stored pictures behind a member's
// session.
func registerPictureRoutes(routes registrar, s *pictures.Store, prefix string, cfg auth.VerifyConfig) {
	routes.Register(picturesRouteName, membersOnly(cfg, s.Handler(prefix)))
}

// membersOnly admits a request whose session verifies as any member,
// and hands next the member as a [pictures.Viewer]. A visitor with no
// valid session meets http.NotFound's plain text whatever the method or
// path, as an unknown picture does; a server failure answers 500.
func membersOnly(cfg auth.VerifyConfig, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := auth.VerifyRequest(cfg, w, r)
		switch {
		case errors.Is(err, ops.CodeUnauthenticated):
			http.NotFound(w, r)
			return
		case err != nil:
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(pictures.WithViewer(r.Context(), pictures.Viewer{UserID: v.Identity.UserID, Admin: v.Admin})))
	})
}

func methodOnly(method string, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			w.Header().Set("Allow", method)
			http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
			return
		}
		h.ServeHTTP(w, r)
	})
}
