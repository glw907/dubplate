// Package subsonic serves the OpenSubsonic API that music apps speak,
// under <prefix>/rest. One [Server] answers every method: it reads the
// credential from the request's own parameters, never a cookie, and
// dispatches by an endpoint table whose rows live in one file per area
// (system, browse, lists, search, media, art, shares, and user).
//
// Every method answers at <prefix>/rest/<name> and at the same path with
// ".view". An answer is XML unless f is "json"; JSONP is not offered, so
// "jsonp" gets XML and no callback is ever written. Every answer carries
// Access-Control-Allow-Origin: * and X-Content-Type-Options: nosniff, and
// none sets a cookie. getOpenSubsonicExtensions alone answers without a
// credential. A method whose task has not landed answers error 0, as an
// unknown method does.
//
// The wire forms come from internal/opensubsonic, which this package
// fills and never extends.
package subsonic
