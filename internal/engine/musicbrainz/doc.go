// Package musicbrainz translates an already-decoded MusicBrainz WS/2
// release into the matcher's vocabulary (internal/engine/matcher),
// builds the Lucene album search query that asks for one, and issues the
// WS/2 requests themselves. Nothing here reads the clock, and only the
// [Client] reaches the network.
//
// The browse fallback beets calls _ensure_complete_recordings
// (beetsplug/musicbrainz.py:602-629) is not ported: it fires when a
// release's medium.tracks sum exceeds BROWSE_MAXTRACKS (500) and issues
// paginated browse_recordings requests.
package musicbrainz
