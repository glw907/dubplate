package matcher

import (
	"errors"
	"strings"
	"testing"
)

// A weight table missing one penalty key is refused where the
// accumulator is built, never as a panic mid-score, and the refusal
// names the key.
//
// Mutation: Validate skips the weight check, so NewCandidates succeeds.
func TestNewCandidatesRefusesAMissingWeight(t *testing.T) {
	tun := testTunables()
	delete(tun.DistanceWeights, "track_length")

	c, err := NewCandidates(tun)
	if c != nil || !errors.Is(err, errInvalidTunable) {
		t.Fatalf("NewCandidates = %v, %v; want nil and an error wrapping errInvalidTunable", c, err)
	}
	if !strings.Contains(err.Error(), `"track_length"`) {
		t.Errorf("error %q does not name the missing key", err)
	}
	if verr := tun.Validate(); !errors.Is(verr, errInvalidTunable) {
		t.Errorf("Validate = %v, want the same refusal", verr)
	}
}

// A weight under a key no component adds is refused too: a misspelled
// key would otherwise leave the real one unweighted.
//
// Mutation: the weight check reads only missing keys, so an extra one
// passes.
func TestNewCandidatesRefusesAnUnknownWeight(t *testing.T) {
	tun := testTunables()
	tun.DistanceWeights["track_length_ms"] = 2.0

	if _, err := NewCandidates(tun); !errors.Is(err, errInvalidTunable) ||
		!strings.Contains(err.Error(), `"track_length_ms"`) {
		t.Fatalf("NewCandidates = %v, want an error wrapping errInvalidTunable naming the key", err)
	}
}

// An unknown required field is refused by NewCandidates, so Add has no
// error left to return.
//
// Mutation: NewCandidates skips Validate, so the accumulator is built.
func TestNewCandidatesRefusesAnUnknownRequired(t *testing.T) {
	tun := testTunables()
	tun.Required = append(tun.Required, "nosuchfield")

	c, err := NewCandidates(tun)
	if c != nil || !errors.Is(err, errInvalidTunable) {
		t.Fatalf("NewCandidates = %v, %v; want nil and an error wrapping errInvalidTunable", c, err)
	}
	if !strings.Contains(err.Error(), `"nosuchfield"`) {
		t.Errorf("error %q does not name the field", err)
	}
}

// The default tunables, with the transliterator installed, build an
// accumulator.
func TestNewCandidatesAcceptsTheDefaults(t *testing.T) {
	if _, err := NewCandidates(testTunables()); err != nil {
		t.Fatalf("NewCandidates(defaults) = %v, want nil", err)
	}
}
