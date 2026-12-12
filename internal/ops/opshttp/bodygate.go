package opshttp

import (
	"sync"

	"github.com/glw907/dubplate/internal/identity"
)

// A bodyGate bounds how many of one operation's bodies the mount reads
// and handles at once, and lets each member hold at most one of them,
// so a member who sends slowly can't keep every other member's request
// waiting.
type bodyGate struct {
	slots chan struct{}
	mu    sync.Mutex
	held  map[identity.UserID]bool
}

func newBodyGate(n int) *bodyGate {
	return &bodyGate{slots: make(chan struct{}, n), held: map[identity.UserID]bool{}}
}

// take admits one request from member without waiting, and returns the
// function that frees its place, or false when every place is held or
// member already holds one.
func (g *bodyGate) take(member identity.UserID) (release func(), ok bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held[member] {
		return nil, false
	}
	select {
	case g.slots <- struct{}{}:
	default:
		return nil, false
	}
	g.held[member] = true
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.held, member)
		<-g.slots
	}, true
}
