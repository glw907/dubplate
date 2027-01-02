package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"time"

	"github.com/glw907/dubplate/internal/id"
	"github.com/glw907/dubplate/internal/identity"
	"github.com/glw907/dubplate/internal/member"
)

// Form fields the handlers read. Both pages post a urlencoded form,
// so no field is ever carried in a query string this package reads.
const (
	addressField = "address"
	tokenField   = "token"
	openField    = "open"
)

// linkMailSubject and linkMailBodyTemplate are the magic-link mail's
// text. The body names no site, no person, and no deployment value
// beyond the link and its expiry, because the same text goes out from
// every install; the link is the whole of what differs. The template
// takes the link and the expiry-in-minutes phrase ("1 minute" or "N
// minutes", built by [expiryMinutesPhrase]), in that order.
const (
	linkMailSubject      = "Your sign-in link"
	linkMailBodyTemplate = "Use this link to sign in:\n\n%s\n\nThe link works only once and expires in %s. If you didn't ask for it, you can ignore this message.\n"
)

// expiryMinutesPhrase renders expiry in whole minutes for the magic-
// link mail, rounding any partial minute up so the mail never
// understates how long the link stays valid: a 90-second expiry reads
// "2 minutes", never "1 minute". It reads "1 minute" singular only
// when the rounded count is exactly one.
func expiryMinutesPhrase(expiry time.Duration) string {
	minutes := int(math.Ceil(expiry.Minutes()))
	if minutes == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", minutes)
}

// Outcomes the handlers answer with, in the "outcome" field of every
// JSON response. The copy a person reads is the page's; these are the
// values a page branches on.
const (
	outcomeSent        = "sent"
	outcomeUnknown     = "unknown"
	outcomeRequested   = "requested"
	outcomeFailed      = "failed"
	outcomeRateLimited = "rate_limited"
	outcomeInvalid     = "invalid_address"
	outcomeTooLarge    = "too_large"
	outcomeMalformed   = "malformed"
	outcomeSignedIn    = "signed_in"
	outcomeRefused     = "refused"
	outcomeSignedOut   = "signed_out"
)

// HandlersConfig is everything [NewHandlers] needs, resolved by the
// caller. Every field is required except Config's previous secrets.
type HandlersConfig struct {
	// Config holds the secrets, the public origin, and the setting
	// readers, as [ConfigFrom] resolves them.
	Config

	Roster  *member.Roster
	Nonces  *NonceStore
	Epoch   *EpochStore
	Limiter *Limiter

	// Send delivers one mail. It is notify.Mailer's Send in
	// production.
	Send func(ctx context.Context, to, subject, body string) error

	// ClientIP returns the client address a request is held
	// accountable for, under the shell's trusted-proxy policy. Every
	// per-client limit and every auth event's log record uses it, and
	// the handlers read no forwarding header of their own.
	ClientIP func(r *http.Request) string

	// Now returns the instant a request is evaluated at.
	Now func() time.Time

	Logger *slog.Logger

	// Prefix is the owned prefix's string form (serve.Prefix's String),
	// so a mailed link lands under the surface the shell routes to this
	// package's own handlers.
	Prefix string
}

// Handlers is the three auth endpoints, as values the shell mounts.
// This package registers no route; the method and path each is served
// on are the mount's.
type Handlers struct {
	// RequestLink takes a posted address and mails it a magic link. A
	// posted submission id rides in the link; a value that spells none
	// is ignored, and the answer is the same either way.
	RequestLink http.Handler

	// ConsumeLink takes a posted magic-link token and, when it is
	// valid and unconsumed, sets a session cookie. Its answer names the
	// submission the link carries, if any. It accepts no destination:
	// the page builds the address it goes on to, never from a value a
	// request supplies.
	ConsumeLink http.Handler

	// SignOut ends the session its cookie carries, refreshed copies
	// included, and clears the cookie. The member's other sessions stay.
	// When the session cannot be recorded as ended, it answers 500 and
	// keeps the cookie. A request with no valid session only clears it.
	SignOut http.Handler
}

// NewHandlers returns the auth endpoints built on cfg.
func NewHandlers(cfg HandlersConfig) Handlers {
	h := &endpoints{cfg: cfg}
	return Handlers{
		RequestLink: http.HandlerFunc(h.requestLink),
		ConsumeLink: http.HandlerFunc(h.consumeLink),
		SignOut:     http.HandlerFunc(h.signOut),
	}
}

type endpoints struct {
	cfg HandlersConfig
}

// answer is every response's JSON body.
type answer struct {
	Outcome      string        `json:"outcome"`
	AdminContact *adminContact `json:"admin_contact,omitempty"`

	// Open is set only beside outcomeSignedIn.
	Open id.ID `json:"open,omitzero"`
}

type adminContact struct {
	DisplayName string `json:"display_name"`
	Address     string `json:"address"`
}

// linkRequestSettings are the values in force a link request reads
// when it starts.
type linkRequestSettings struct {
	bodyCap int64
	expiry  time.Duration
	generic bool
}

// readLinkRequestSettings reads the settings a link request uses.
func (h *endpoints) readLinkRequestSettings(ctx context.Context) (linkRequestSettings, error) {
	var s linkRequestSettings
	var err error
	if s.generic, err = readSetting(ctx, h.cfg.GenericAnswer); err != nil {
		return s, err
	}
	if s.bodyCap, err = readSetting(ctx, h.cfg.BodyCap); err != nil {
		return s, err
	}
	s.expiry, err = readSetting(ctx, h.cfg.LinkExpiry)
	return s, err
}

// requestLink runs a fixed order: charge the client's link-request
// limit, read the settings it uses, cap the body and parse it,
// normalize the address, resolve it against the roster, charge the
// address's limit for a known address only, and only then spend mail.
// The client is charged before the body is even read, so an oversized
// or unparseable body, and an address that fails to normalize, all
// still cost the client a request, matching consumeLink's own order of
// charging its client limit before its own readForm. An unknown
// address is never charged, so a flood of made-up addresses cannot
// fill the per-address map and evict a member's spent bucket.
//
// The settings are read before the body is parsed, so a failed read
// answers a member, a stranger, and an address that does not parse
// with the same server error.
//
// Under the kind answer a known address over its limit is refused with
// 429, which tells the requester nothing the kind answer's unknown
// reply does not. Under the generic answer it is told requested and
// sent nothing, the same bytes an unknown address receives.
//
// Under the generic answer the response is written before the mail is
// attempted and does not depend on its result. Waiting would hand a
// stranger the membership the generic answer exists to hide, twice
// over: a known address's failed send would answer differently from an
// unknown address, and a known address would take an SMTP round trip
// longer to answer.
func (h *endpoints) requestLink(w http.ResponseWriter, r *http.Request) {
	now := h.cfg.Now()
	clientIP := h.cfg.ClientIP(r)
	log := h.cfg.Logger.With("client_ip", clientIP)

	if err := h.cfg.Limiter.allowLinkClient(now, clientIP); err != nil {
		log.Warn("auth rate limit tripped", "reason", err.Error())
		writeAnswer(w, http.StatusTooManyRequests, answer{Outcome: outcomeRateLimited})
		return
	}
	vals, err := h.readLinkRequestSettings(r.Context())
	if err != nil {
		failSetting(w, log, err)
		return
	}
	if !readForm(w, r, vals.bodyCap, log) {
		return
	}
	address, err := identity.NormalizeAddress(r.PostForm.Get(addressField))
	if err != nil {
		log.Info("auth link request refused", "reason", err.Error())
		writeAnswer(w, http.StatusBadRequest, answer{Outcome: outcomeInvalid})
		return
	}
	open := ParseOpen(r.PostForm[openField])
	found, err := h.cfg.Roster.Lookup(r.Context(), address)
	known := err == nil
	if err != nil && !errors.Is(err, member.ErrMemberNotFound) {
		// A roster that fails to load is never reported as an unknown
		// address: the kind answer would hand a member the admin
		// contact meant for a stranger. The generic answer's bytes stay
		// the same, so the failure reaches the log alone.
		log.Error("auth roster unavailable", "reason", err.Error())
		if vals.generic {
			writeAnswer(w, http.StatusOK, answer{Outcome: outcomeRequested})
			return
		}
		writeAnswer(w, http.StatusInternalServerError, answer{Outcome: outcomeFailed})
		return
	}
	if known {
		if err := h.cfg.Limiter.allowLinkAddress(now, address); err != nil {
			log.Warn("auth rate limit tripped", "reason", err.Error())
			if vals.generic {
				writeAnswer(w, http.StatusOK, answer{Outcome: outcomeRequested})
				return
			}
			writeAnswer(w, http.StatusTooManyRequests, answer{Outcome: outcomeRateLimited})
			return
		}
	}

	if vals.generic {
		log.Info("auth link requested", "known", known)
		writeAnswer(w, http.StatusOK, answer{Outcome: outcomeRequested})
		if known {
			// The send outlives the request, so it runs under a
			// context the request's end does not cancel. The mail
			// transport bounds every dial and command with its own
			// deadline, which is what bounds the goroutine.
			ctx := context.WithoutCancel(r.Context())
			go func() {
				if err := h.sendLink(ctx, now, vals.expiry, found.Address, open); err != nil {
					h.logSendFailure(log, err)
				}
			}()
		}
		return
	}

	if !known {
		contact, err := h.adminContact(r.Context())
		if err != nil {
			log.Error("auth roster unavailable", "reason", err.Error())
			writeAnswer(w, http.StatusInternalServerError, answer{Outcome: outcomeFailed})
			return
		}
		log.Info("auth link requested", "known", false)
		writeAnswer(w, http.StatusOK, answer{Outcome: outcomeUnknown, AdminContact: contact})
		return
	}
	if err := h.sendLink(r.Context(), now, vals.expiry, found.Address, open); err != nil {
		h.logSendFailure(log, err)
		if errors.Is(err, errRateLimited) {
			writeAnswer(w, http.StatusTooManyRequests, answer{Outcome: outcomeRateLimited})
			return
		}
		writeAnswer(w, http.StatusInternalServerError, answer{Outcome: outcomeFailed})
		return
	}
	log.Info("auth link requested", "known", true)
	writeAnswer(w, http.StatusOK, answer{Outcome: outcomeSent})
}

// ParseOpen returns the submission id that values, every value a request
// gave for "open", names. It returns the zero id when they name none:
// no value, more than one, or something that is no id. It reports no
// reason, so a caller cannot tell the requester or a log one apart.
func ParseOpen(values []string) id.ID {
	if len(values) != 1 {
		return id.ID{}
	}
	open, err := id.Parse(values[0])
	if err != nil {
		return id.ID{}
	}
	return open
}

// sendLink charges the global mail ceiling, mints a link for address
// carrying open and expiring after expiry, and mails it.
func (h *endpoints) sendLink(ctx context.Context, now time.Time, expiry time.Duration, address string, open id.ID) error {
	if err := h.cfg.Limiter.allowLinkMail(now); err != nil {
		return err
	}
	token, _, err := MintLink(h.cfg.LinkSecret, address, open, now, expiry)
	if err != nil {
		return err
	}
	link, err := linkURL(h.cfg.PublicOrigin, h.cfg.Prefix, token)
	if err != nil {
		return err
	}
	phrase := expiryMinutesPhrase(expiry)
	return h.cfg.Send(ctx, address, linkMailSubject, fmt.Sprintf(linkMailBodyTemplate, link, phrase))
}

// failSetting answers a request whose setting read failed with a
// server error, logging the setting's key and never err's text.
func failSetting(w http.ResponseWriter, log *slog.Logger, err error) {
	log.Error("auth setting unreadable", "reason", settingFailureReason(err))
	writeAnswer(w, http.StatusInternalServerError, answer{Outcome: outcomeFailed})
}

func (h *endpoints) logSendFailure(log *slog.Logger, err error) {
	if errors.Is(err, errRateLimited) {
		log.Warn("auth rate limit tripped", "reason", err.Error())
		return
	}
	log.Error("auth link send failed", "reason", err.Error())
}

// adminContact returns the first admin on the roster, or nil when the
// roster names none. A roster that fails to load returns its error.
func (h *endpoints) adminContact(ctx context.Context) (*adminContact, error) {
	members, err := h.cfg.Roster.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.Admin {
			return &adminContact{DisplayName: m.DisplayName, Address: m.Address}, nil
		}
	}
	return nil, nil
}

// consumeLink runs a fixed order, and no step may move: the per-client
// limit, then the token's MAC and expiry, then the roster, then the
// revocation epoch, then the session's lifetime and cap, then the
// nonce insert, and only then the session.
//
// The limit comes first because a forged token fails at the MAC, so a
// limit anywhere after it never sees the flood it exists to bound. The
// roster and epoch checks precede the insert so a link for a removed or
// revoked member consumes nothing, and the session is minted only once
// the insert has succeeded, so a replay can never mint a second one.
// The lifetime and cap are read before the insert, so a failed read
// leaves the link unconsumed for a retry.
//
// Every refusal after the limit answers the same bytes, whatever the
// cause, and any error but a failed setting read refuses; the cause
// reaches the server log alone. A failed setting read says nothing
// about the token, and answers as a server error. The log names the
// path and never the query. A mailed link carries its token in the
// fragment, which no browser sends, but a hand-edited link may still
// put one in the query.
func (h *endpoints) consumeLink(w http.ResponseWriter, r *http.Request) {
	now := h.cfg.Now()
	clientIP := h.cfg.ClientIP(r)
	log := h.cfg.Logger.With("client_ip", clientIP, "path", r.URL.Path)

	if err := h.cfg.Limiter.allowConsumption(now, clientIP); err != nil {
		log.Warn("auth rate limit tripped", "reason", err.Error())
		writeAnswer(w, http.StatusTooManyRequests, answer{Outcome: outcomeRateLimited})
		return
	}
	bodyCap, err := readSetting(r.Context(), h.cfg.BodyCap)
	if err != nil {
		failSetting(w, log, err)
		return
	}
	if !readForm(w, r, bodyCap, log) {
		return
	}

	in, err := h.consume(r.Context(), now, r.PostForm.Get(tokenField))
	if errors.Is(err, errSettingUnreadable) {
		failSetting(w, log, err)
		return
	}
	if err != nil {
		log.Info("auth link consumption failed", "reason", err.Error())
		writeAnswer(w, http.StatusBadRequest, answer{Outcome: outcomeRefused})
		return
	}
	http.SetCookie(w, sessionCookie(in.cookie, now, in.session.ExpiresAt))
	log.Info("auth link consumed")
	writeAnswer(w, http.StatusOK, answer{Outcome: outcomeSignedIn, Open: in.open})
}

// signIn is what a consumed link yields: the session, its signed cookie
// value, and the submission id the link carried.
type signIn struct {
	cookie  string
	session Session
	open    id.ID
}

// consume verifies token and consumes its nonce, returning the sign-in
// it yields, zero beside any error. Any non-nil error but one wrapping
// errSettingUnreadable is a refusal.
func (h *endpoints) consume(ctx context.Context, now time.Time, token string) (signIn, error) {
	tok, err := VerifyLink(h.cfg.LinkSecret, h.cfg.PreviousLinkSecret, token, now)
	if err != nil {
		return signIn{}, err
	}
	if _, err := h.cfg.Roster.Lookup(ctx, tok.Address); err != nil {
		return signIn{}, err
	}
	if err := h.cfg.Epoch.checkLink(tok); err != nil {
		return signIn{}, err
	}
	lifetime, err := readSetting(ctx, h.cfg.SessionLifetime)
	if err != nil {
		return signIn{}, err
	}
	absoluteCap, err := readSetting(ctx, h.cfg.SessionAbsoluteCap)
	if err != nil {
		return signIn{}, err
	}
	if err := h.cfg.Nonces.insert(ctx, tok.Nonce, now, tok.ExpiresAt); err != nil {
		return signIn{}, err
	}
	cookie, sess, err := MintSession(h.cfg.SessionSecret, tok.Address, now, lifetime, absoluteCap)
	if err != nil {
		return signIn{}, err
	}
	return signIn{cookie: cookie, session: sess, open: tok.Open}, nil
}

// signOut caps and reads its body like every auth endpoint, though at
// the body cap's registered ceiling rather than its value in force,
// then records the session as signed out and clears its cookie. The
// record comes before the answer, so no member reads "signed out" while a
// copy of the cookie still verifies.
func (h *endpoints) signOut(w http.ResponseWriter, r *http.Request) {
	log := h.cfg.Logger.With("client_ip", h.cfg.ClientIP(r))
	if !readForm(w, r, requestBodyCapCeiling, log) {
		return
	}
	if err := h.endSession(r); err != nil {
		log.Error("auth sign-out failed", "reason", err.Error())
		writeAnswer(w, http.StatusInternalServerError, answer{Outcome: outcomeFailed})
		return
	}
	http.SetCookie(w, clearSessionCookie())
	log.Info("auth signed out")
	writeAnswer(w, http.StatusOK, answer{Outcome: outcomeSignedOut})
}

// endSession records r's session as signed out. Only a cookie that
// verifies names a session, so any other leaves nothing to end.
func (h *endpoints) endSession(r *http.Request) error {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return nil
	}
	sess, err := authenticateSession(h.cfg.SessionSecret, h.cfg.PreviousSessionSecret, cookie.Value)
	if err != nil {
		return nil
	}
	return h.cfg.Epoch.recordSignOut(sess)
}

// readForm caps r's body at bodyCap and parses it, answering the
// request itself and reporting false when either step refuses. The cap
// is installed before the parser runs, so an oversized body is refused
// having been read no further than the cap.
func readForm(w http.ResponseWriter, r *http.Request, bodyCap int64, log *slog.Logger) bool {
	r.Body = http.MaxBytesReader(w, r.Body, bodyCap)
	err := r.ParseForm()
	if err == nil {
		return true
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		log.Info("auth request refused", "reason", "body exceeds cap")
		writeAnswer(w, http.StatusRequestEntityTooLarge, answer{Outcome: outcomeTooLarge})
		return false
	}
	log.Info("auth request refused", "reason", "body does not parse")
	writeAnswer(w, http.StatusBadRequest, answer{Outcome: outcomeMalformed})
	return false
}

// writeAnswer writes a as the JSON response with status. Every auth
// response is no-store: one carries a session cookie, and none is a
// document a cache should replay.
func writeAnswer(w http.ResponseWriter, status int, a answer) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// A failed write means the client has gone, and there is no one
	// left to answer.
	_ = json.NewEncoder(w).Encode(a)
}
