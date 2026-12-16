# 82. A sign-in link carries its token in the fragment

## Status

Accepted

## Context

A mailed sign-in link carried its token in the query, `?t=`, so a front that logs the request line held a
redeemable token until the member clicked (BACKLOG #13). Options: the query, with a runbook rule to drop it
from access logs; the path; the fragment. The plainest option is the query, the usual form. A browser never
sends a fragment in a request (RFC 3986, section 3.5). Record 0054 sets the link and cookie this carries.

## Decision

The mailed link carries the token as `#t=<token>`. The link page's client hook reads the fragment alone,
holds the token in memory, and removes the fragment before the router reads the address. The token leaves
the browser only in the consume request's body, after the member's click. A token in the query is never read.

## Consequences

Holding it costs a link that a mail client which drops fragments cannot use; the member sees the missing-link
line. Undoing it means returning to the query and its log rule. `TestLinkURL` and the rendered row
`auth/interstitial/token-order` hold it.
