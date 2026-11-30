// Package analysis loads and checks the derived ledgers under
// corpus/analysis against the committed corpus. Each ledger has a
// loader that takes the analysis directory and a checker that reports
// every failure it finds, not just the first. Everything here is pure
// Go over committed files, so the repository gate runs it with no venv,
// no network, and no shim process.
//
// Beside the ledgers, each corpus case carries a claims.json: its
// author's assertions about the derived record, checked against that
// record so a case that stops exercising its behavior fails even when
// it still re-derives cleanly.
//
// The derivations that write these ledgers live in
// internal/harness/corpus/oracle behind the oracle build tag. This
// package never runs them: it reads what they committed, so a stale
// ledger fails the gate rather than aging quietly.
package analysis
