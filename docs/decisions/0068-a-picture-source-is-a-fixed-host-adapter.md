# 68. A picture source is a fixed-host adapter

## Status

Accepted

## Context

The server fetches pictures from other hosts. The options are fetching any URL a database names, as
MusicBrainz's `image` relation would have it, a proxy, and one adapter per source with fixed hosts.
The plainest option is fetching any URL a database names.

## Decision

Each source declares its hosts, and the fetcher refuses every other host, and any scheme but HTTPS,
before the first request and on each redirect hop, so no client or database supplies a URL. Following
a source's terms is the operator's call: a source whose terms bar keeping a copy starts off, beside
its note. Navidrome's external-agent order is adopted, and its lack of a picker is declined.

## Consequences

Holding it costs an adapter per source. Undoing it means auditing every stored URL.
`TestFetchRefusesAnUnlistedHost` holds it.
