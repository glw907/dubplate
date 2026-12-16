package matcher

import "testing"

// TestDistanceWithout holds DistanceWithout to the top candidate of the
// corpus case rec-max-rec-missing-tracks-downgrade: eleven files that
// match eleven of a twelve-track release exactly. Its penalties are
// rebuilt here as beets adds them, one zero "tracks" penalty a pair,
// zeros for artist, album, album_id, and year, and one whole
// missing_tracks penalty. The case's expected distance,
// 0.025787965616045846, is 0.9/34.9, so the rebuild is exact; without
// missing_tracks nothing is left but zeros.
func TestDistanceWithout(t *testing.T) {
	d := NewDistance(testTunables())
	for _, key := range []string{"artist", "album", "year", "album_id"} {
		d.Add(key, 0)
	}
	for range 11 {
		d.Add("tracks", 0)
	}
	d.Add("missing_tracks", 1)

	if got := d.Distance(); got != 0.025787965616045846 {
		t.Fatalf("Distance() = %v, want the case's 0.025787965616045846", got)
	}
	if got := d.DistanceWithout("missing_tracks"); got != 0 {
		t.Errorf(`DistanceWithout("missing_tracks") = %v, want 0`, got)
	}
	// A key the distance never added leaves it whole.
	if got := d.DistanceWithout("unmatched_tracks"); got != 0.025787965616045846 {
		t.Errorf(`DistanceWithout("unmatched_tracks") = %v, want 0.025787965616045846`, got)
	}
	// Leaving out a zero key shrinks the denominator: 0.9 / (34.9 - 5).
	if got := d.DistanceWithout("album_id"); got != 0.9/29.9 {
		t.Errorf(`DistanceWithout("album_id") = %v, want %v`, got, 0.9/29.9)
	}
	if got := NewDistance(testTunables()).DistanceWithout("missing_tracks"); got != 0 {
		t.Errorf("an empty distance without a key = %v, want 0", got)
	}
}
