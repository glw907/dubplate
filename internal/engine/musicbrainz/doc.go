// Package musicbrainz translates an already-decoded MusicBrainz WS/2
// release into the matcher's vocabulary (internal/engine/matcher),
// builds the Lucene album search query that asks for one (query.go), and
// issues the WS/2 requests themselves (client.go). Nothing here reads
// the clock, and the client is the only file that reaches the network
// at all.
//
// Two things this package deliberately does not do. First, the browse
// fallback beets calls _ensure_complete_recordings
// (beetsplug/musicbrainz.py:602-629) is not ported: it fires when a
// release's medium.tracks sum exceeds BROWSE_MAXTRACKS (500) and issues
// paginated browse_recordings requests. Second, no Unicode
// normalization runs anywhere in this package, matching pinned beets:
// no beets translation call site invokes unicodedata.normalize.
package musicbrainz
