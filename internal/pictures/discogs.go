package pictures

import "context"

// discogs is the Discogs cover and photo source. It answers a clean
// nothing until its adapter is built.
type discogs struct{}

func newDiscogs(sourceDeps) source { return discogs{} }

func (discogs) find(context.Context, target, mode) ([]candidate, error) { return nil, nil }
