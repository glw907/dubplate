package pictures

import "context"

// commons is the Wikimedia Commons photo source. It answers a clean
// nothing until its adapter is built.
type commons struct{}

func newCommons(sourceDeps) source { return commons{} }

func (commons) find(context.Context, target, mode) ([]candidate, error) { return nil, nil }
