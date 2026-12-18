// Package opensubsonic speaks the OpenSubsonic protocol. It names the
// protocol's vocabulary (the response [Format], the [Envelope], its
// [Error] element and [Code], and the [Payload] types a server sends).
// Its [Client] issues requests and returns each response verbatim beside
// its parsed envelope, and its [Server] encodes a server's envelope in
// either format.
//
// Behavior cites the OpenSubsonic documentation (https://opensubsonic.netlify.app/docs/):
// "Authentication" for the legacy token scheme, "Response" for the envelope in
// both formats, and "Error handling" for the failed-status form.
//
// This directory is the root of the protocol layer. Nothing under it imports a
// dubplate package outside it, so the layer can be published as its own
// module; the opensubsonic row of TestLayering in internal/archtest holds
// that boundary.
package opensubsonic
