/**
 * Composes a page `<title>` from one of the deck's state strings and
 * the site name the server stamps into every document. Reads the meta
 * as text, so `deck.ts` stays import-free: this is the module's one
 * caller under Node's type-stripping loader, and the pages' other
 * caller through `#lib/copy/title.js`.
 */

/** The meta the document stamps the group's site name into (`internal/serve/document.go`). */
const SITE_NAME_META = 'dubplate-site-name';

/**
 * The `<title>` text for `state`, given the served site name. An empty
 * `siteName` (the meta stamp is absent) returns `state` alone, with no
 * dangling separator.
 */
export function pageTitle(state: string, siteName: string): string {
  return siteName ? `${state} · ${siteName}` : state;
}

/**
 * The site name the served document stamps into its
 * `dubplate-site-name` meta, read as text, or `''` when the meta is
 * absent, so a caller decides for itself how to degrade. It reads
 * `document` when called, never at module load: the rendered harness
 * and the deck gate import this module under Node, where no document
 * exists. Every page renders in the browser only (`ssr = false`), so a
 * component may call it at setup.
 */
export function servedSiteName(): string {
  return document.querySelector(`meta[name="${SITE_NAME_META}"]`)?.getAttribute('content') ?? '';
}

/**
 * The document `<title>` for `state`, composed with the served site
 * name. Every page writes its own `<svelte:head>` block around this:
 * with `ssr` off no built document carries a title, so the route
 * source is where `TestRoutes_EveryPageHasAUniqueTitle` reads it.
 */
export function documentTitle(state: string): string {
  return pageTitle(state, servedSiteName());
}
