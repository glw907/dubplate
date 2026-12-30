# 100. A sign-in link may carry one waiting item

## Status

Accepted

## Context

An ask's email opens one item on "Waiting on you". A signed-out admin met the login page, and the mailed link always
went on to Add music, so the item was lost. Options: a cookie, which a link opened in another browser never sees; an
id inside the signed token; an address in the query. The plainest option is the address, which lets a crafted link
choose where a sign-in lands. Record 0054 sets the token, and record 0082
puts it in the fragment.

## Decision

The token gains one field, a submission id or nothing, inside its MAC under `dubplate-link-2`. The server parses the
id wherever it enters and builds the address itself. No request supplies an address or page name. The consume answer
names the id only after the sign-in succeeds, and the page opens it on the member's click.

## Consequences

Holding it costs one token field and a second place that parses the id. A link mailed before the change is refused.
Undoing it means a new link version without the field. `TestLinkCarriesOpen` and the rendered row
`auth/open/new-tab` hold it.
