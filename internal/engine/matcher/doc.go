// Package matcher is the Go port of beets' scoring core: the tunable
// surface, the vocabulary a candidate release and a user's item are
// expressed in, the [Distance] accumulator and the penalty components
// that compose it, and the candidate set and recommendation built on
// them. It never imports internal/harness and never reads a clock;
// every citation is checked against pinned beets 2.14.1.
package matcher
