// Package autotag is the engine's matching entry point: it fetches
// candidate releases from MusicBrainz and scores them with matcher, as
// beets' tag_album does (autotag/match.py:383-468).
//
// It never imports internal/harness and never reads the clock: every
// evaluation date this package uses is a parameter.
package autotag
