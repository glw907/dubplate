package pictures

import "context"

// deezer is the Deezer cover and photo source. It answers a clean
// nothing until its adapter is built.
type deezer struct{}

func newDeezer(sourceDeps) source { return deezer{} }

func (deezer) find(context.Context, target, mode) ([]candidate, error) { return nil, nil }
