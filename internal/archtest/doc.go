// Package archtest holds the module's architecture rules that need code.
// Its tests read the whole repository, so the package exports nothing.
//
// A rule about one file's direct imports is a depguard rule in
// .golangci.yml. A rule this package holds needs more than that: the
// dependency closure `go list -deps` reports, or a read of the syntax
// tree for clock reads, sentinel text, and the names a file selects
// from the settings package.
package archtest
