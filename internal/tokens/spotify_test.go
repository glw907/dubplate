package tokens

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// Spotify-shaped values: 32 hexadecimal characters each, made up for
// the test.
const (
	spotifyID     = "0123456789abcdef0123456789abcdef"
	spotifySecret = "FEDCBA9876543210fedcba9876543210" // made up; secret-guard-allow gitleaks:allow
)

// spotifyTakes answers Spotify's token endpoint 200 for the client id
// and secret it was made with and 400 for any other pair, as the
// endpoint answered a wrong secret in research's probe. It records each
// body it was sent in bodies.
func spotifyTakes(id, secret string, bodies *[]string) func(r *http.Request) (*http.Response, error) {
	return func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://accounts.spotify.com/api/token" {
			return respond(r, http.StatusNotFound, nil, ""), nil
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		*bodies = append(*bodies, string(body))
		if gotID, gotSecret, ok := r.BasicAuth(); ok && gotID == id && gotSecret == secret {
			return respond(r, http.StatusOK, nil, `{"access_token":"fixture-token","token_type":"Bearer","expires_in":3600}`), nil
		}
		return respond(r, http.StatusBadRequest, nil, `{"error":"invalid_client","error_description":"Invalid client secret"}`), nil
	}
}

// TestTokensSpotify proves Spotify's two values save only together,
// each 32 hexadecimal characters, after the token endpoint grants a
// client-credentials token for them; and that the endpoint's 400 refuses
// the pair and writes nothing, keeping a pair saved before.
func TestTokensSpotify(t *testing.T) {
	good := map[string]string{"client_id": spotifyID, "client_secret": spotifySecret}

	t.Run("the service takes the pair", func(t *testing.T) {
		var bodies []string
		fake := useService(t, spotifyTakes(spotifyID, spotifySecret, &bodies))
		state := t.TempDir()
		leaf := Leaf(state)
		if err := save(t, leaf, "spotify", good); err != nil {
			t.Fatalf("save = %v, want nil", err)
		}
		sent := fake.requests()
		if len(sent) != 1 {
			t.Fatalf("the check sent %d requests, want one", len(sent))
		}
		r := sent[0]
		if r.Method != http.MethodPost || r.URL.String() != "https://accounts.spotify.com/api/token" {
			t.Errorf("the check sent %s %s, want POST https://accounts.spotify.com/api/token", r.Method, r.URL)
		}
		if got := r.Header.Get("Content-Type"); got != "application/x-www-form-urlencoded" {
			t.Errorf("Content-Type = %q, want a form", got)
		}
		if len(bodies) != 1 || bodies[0] != "grant_type=client_credentials" {
			t.Errorf("bodies = %q, want one grant_type=client_credentials", bodies)
		}
		got, set, err := leaf.Values("spotify")
		if err != nil || !set || got["client_id"] != spotifyID || got["client_secret"] != spotifySecret || len(got) != 2 {
			t.Errorf("Values = %v, %v, %v; want the saved pair", got, set, err)
		}
		if mode := fileMode(t, filepath.Join(state, "tokens", "spotify")); mode != FileMode {
			t.Errorf("file mode = %#o, want %#o", mode, FileMode)
		}
	})

	t.Run("a 400 refuses and writes nothing", func(t *testing.T) {
		var bodies []string
		fake := useService(t, spotifyTakes(spotifyID, spotifySecret, &bodies))
		state := t.TempDir()
		leaf := Leaf(state)
		wrong := map[string]string{"client_id": spotifyID, "client_secret": "00000000000000000000000000000000"}
		if err := save(t, leaf, "spotify", wrong); !errors.Is(err, ErrRefused) {
			t.Fatalf("save = %v, want ErrRefused", err)
		}
		if len(fake.requests()) != 1 {
			t.Errorf("the check sent %d requests, want one", len(fake.requests()))
		}
		if _, err := os.Stat(filepath.Join(state, "tokens", "spotify")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("token file after a refusal: %v, want none", err)
		}
		if err := save(t, leaf, "spotify", good); err != nil {
			t.Fatalf("save the good pair = %v", err)
		}
		if err := save(t, leaf, "spotify", wrong); !errors.Is(err, ErrRefused) {
			t.Fatalf("save over a saved pair = %v, want ErrRefused", err)
		}
		if got, _, err := leaf.Values("spotify"); err != nil || got["client_secret"] != spotifySecret {
			t.Errorf("Values after a refused replacement = %v, %v; want the first pair kept", got, err)
		}
	})

	t.Run("a 503 is unavailable and writes nothing", func(t *testing.T) {
		useService(t, func(r *http.Request) (*http.Response, error) {
			return respond(r, http.StatusServiceUnavailable, nil, ""), nil
		})
		state := t.TempDir()
		if err := save(t, Leaf(state), "spotify", good); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("save = %v, want ErrUnavailable", err)
		}
		if _, err := os.Stat(filepath.Join(state, "tokens", "spotify")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("token file after a 503: %v, want none", err)
		}
	})

	shapes := []struct {
		name   string
		values map[string]string
	}{
		{"no client secret", map[string]string{"client_id": spotifyID}},
		{"no client id", map[string]string{"client_secret": spotifySecret}},
		{"neither", map[string]string{}},
		{"a 31-character id", map[string]string{"client_id": spotifyID[:31], "client_secret": spotifySecret}},
		{"a 33-character secret", map[string]string{"client_id": spotifyID, "client_secret": spotifySecret + "0"}},
		{"a letter past f", map[string]string{"client_id": "g123456789abcdef0123456789abcdef", "client_secret": spotifySecret}},
		{"the dots a page shows", map[string]string{"client_id": spotifyID, "client_secret": "••••••••••••••••••••••••••••••••"}},
		{"a third value", map[string]string{"client_id": spotifyID, "client_secret": spotifySecret, "token": spotifyID}},
		{"Discogs' value", map[string]string{"token": goodToken}},
	}
	for _, tt := range shapes {
		t.Run("refused before sending: "+tt.name, func(t *testing.T) {
			var bodies []string
			fake := useService(t, spotifyTakes(spotifyID, spotifySecret, &bodies))
			state := t.TempDir()
			if err := save(t, Leaf(state), "spotify", tt.values); !errors.Is(err, ErrInvalidValues) {
				t.Fatalf("save = %v, want ErrInvalidValues", err)
			}
			if n := len(fake.requests()); n != 0 {
				t.Errorf("the check sent %d requests, want none", n)
			}
			if _, err := os.Stat(filepath.Join(state, "tokens", "spotify")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("token file: %v, want none", err)
			}
		})
	}
}
