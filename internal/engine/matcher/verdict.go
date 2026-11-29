package matcher

import "fmt"

// A Recommendation is beets' Recommendation (autotag/match.py:39-47).
// The values are ordered so that Go's min reproduces the max_rec
// downgrade's own min(rec, max_rec) (match.py:321).
type Recommendation int

const (
	RecNone Recommendation = iota
	RecLow
	RecMedium
	RecStrong
)

// recNames holds the names beets' as_choice accepts for a max_rec level
// (match.py:313-320), indexed by Recommendation.
var recNames = [...]string{"none", "low", "medium", "strong"}

// String returns the name beets uses, which is also the name
// cassette.Expected.Recommendation carries.
func (r Recommendation) String() string {
	if !r.valid() {
		return fmt.Sprintf("Recommendation(%d)", int(r))
	}
	return recNames[r]
}

func (r Recommendation) valid() bool {
	return r >= RecNone && r <= RecStrong
}

// An Action is the decision beets takes unprompted
// (beets/importer/actions.py:8-19), lowercased as the shim records it
// and with "ask" standing for beets' None return
// (derive_oracle.py:206).
type Action string

const (
	ActionApply Action = "apply"
	ActionSkip  Action = "skip"
	ActionAsIs  Action = "asis"
	ActionAsk   Action = "ask"
)

// quietFallbacks and noneRecActions are the as_choice sets beets
// resolves import.quiet_fallback and import.none_rec_action against.
// They differ on purpose: a shared set would bless quiet_fallback:
// apply, which confuse raises on.
var (
	// as_choice({"skip": SKIP, "asis": ASIS})
	// (ui/commands/import_/session.py:377-379).
	quietFallbacks = []Action{ActionSkip, ActionAsIs}
	// as_choice({"skip": SKIP, "asis": ASIS, "ask": None})
	// (ui/commands/import_/session.py:383-389).
	noneRecActions = []Action{ActionSkip, ActionAsIs, ActionAsk}
)

// Recommend is _recommendation (autotag/match.py:269-323). It grades
// cands[0] and measures the gap to cands[1], in whatever order the
// caller chose; an empty slice returns RecNone.
//
// The three thresholds are asymmetric on purpose: strong compares with a
// strict < and medium with an inclusive <= (match.py:285, 288). That
// asymmetry is the whole reason corpus/analysis/proximity.json exists,
// so a case sitting exactly on a threshold admits no epsilon.
func Recommend(tun Tunables, cands []Candidate) Recommendation {
	if len(cands) == 0 {
		return RecNone
	}

	minDist := cands[0].Dist.Distance()
	var rec Recommendation
	switch {
	case minDist < tun.StrongRecThresh:
		rec = RecStrong
	case minDist <= tun.MediumRecThresh:
		rec = RecMedium
	case len(cands) == 1:
		rec = RecLow
	case cands[1].Dist.Distance()-minDist >= tun.RecGapThresh:
		rec = RecLow
	default:
		// Return immediately. Can't be downgraded any further
		// (match.py:300-302).
		return RecNone
	}

	return downgrade(tun, cands[0].Dist, rec)
}

// downgrade applies match.py:304-322's min(rec, max_rec) ladder. The
// key set against which max_rec is applied is the nonzero view, unioned
// with every track sub-distance's nonzero keys: a key added at 0.0
// never downgrades.
func downgrade(tun Tunables, dist *Distance, rec Recommendation) Recommendation {
	for _, key := range dist.nonzeroKeys() {
		if capped, ok := tun.MaxRec[key]; ok {
			rec = min(rec, capped)
		}
	}
	for _, track := range dist.Tracks {
		for _, key := range track.Dist.nonzeroKeys() {
			if capped, ok := tun.MaxRec[key]; ok {
				rec = min(rec, capped)
			}
		}
	}
	return rec
}

// ActionFor is _summary_judgment
// (beets/ui/commands/import_/session.py:365-396).
//
// The quiet branch is tested FIRST, so Timid and NoneRecAction are
// unreachable whenever Quiet is set. Every committed corpus record was
// derived with quiet forced true (derive_oracle.py:204), so the corpus
// grades two of this function's five outcomes; the unit tests grade
// the rest. tun must have passed [Tunables.Validate], which holds
// QuietFallback and NoneRecAction to the actions beets accepts for them.
func ActionFor(tun Tunables, rec Recommendation) Action {
	if tun.Quiet {
		if rec == RecStrong {
			return ActionApply
		}
		return tun.QuietFallback
	}

	if tun.Timid {
		return ActionAsk
	}

	if rec == RecNone {
		return tun.NoneRecAction
	}

	return ActionAsk
}
