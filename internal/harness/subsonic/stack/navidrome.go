package stack

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/glw907/dubplate/internal/opensubsonic"
)

// errLibrary marks a Navidrome library the stack could not create.
var errLibrary = errors.New("navidrome library creation failed")

// addLibraries creates every collection after the first as a Navidrome
// library, through the web API the admin page uses: it waits for ping,
// polls the admin login until it answers, then posts one creation per
// collection. The first admin sees every library without a grant.
func (s *Stack) addLibraries(ctx context.Context, cfg Config, o Oracle) error {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	c := o.Client(probeTimeout)
	hc := &http.Client{Timeout: probeTimeout}

	if err := pollUntil(ctx, func() bool {
		_, err := c.Do(ctx, "ping", nil, opensubsonic.JSON)
		return err == nil
	}); err != nil {
		return fmt.Errorf("%w: %s did not answer ping: %w", errNotReady, o.Name, err)
	}

	login, err := json.Marshal(struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}{o.User, o.Password})
	if err != nil {
		return fmt.Errorf("encode login: %w", err)
	}
	var token string
	if err := pollUntil(ctx, func() bool {
		status, body, err := postJSON(ctx, hc, o.BaseURL+"/auth/login", "", login)
		if err != nil || status != http.StatusOK {
			return false
		}
		var resp struct {
			Token string `json:"token"`
		}
		if json.Unmarshal(body, &resp) != nil {
			return false
		}
		token = resp.Token
		return token != ""
	}); err != nil {
		return fmt.Errorf("%w: %s login did not succeed: %w", errNotReady, o.Name, err)
	}

	for _, col := range cfg.Collections[1:] {
		req, err := json.Marshal(struct {
			Name string `json:"name"`
			Path string `json:"path"`
		}{col.Name, cfg.mount(col)})
		if err != nil {
			return fmt.Errorf("encode library %s: %w", col.Name, err)
		}
		status, body, err := postJSON(ctx, hc, o.BaseURL+"/api/library", "Bearer "+token, req)
		if err != nil {
			return fmt.Errorf("%w: collection %s: %w", errLibrary, col.Name, err)
		}
		if status != http.StatusOK {
			return fmt.Errorf("%w: collection %s: status %d: %s", errLibrary, col.Name, status, s.redact(strings.TrimSpace(string(body))))
		}
	}
	return nil
}

// postJSON posts body to url and returns the status and the response body.
// A non-empty auth is sent as Navidrome's X-ND-Authorization header.
func postJSON(ctx context.Context, hc *http.Client, url, auth string, body []byte) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("X-ND-Authorization", auth)
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return resp.StatusCode, b, err
}
