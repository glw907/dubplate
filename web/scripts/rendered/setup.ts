/**
 * The setup page's rendered rows. Each reaches the real server: the
 * admin gate, the page's document, and the styled not-found document the
 * gate answers anyone else with. Nothing is intercepted.
 */
import { TITLES } from '../../src/lib/copy/deck.ts';
import { SETUP_TITLES } from '../../src/lib/copy/setup.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { SESSION_COOKIE, guardedRow, showsHeading, styledNotFound, type Kit, type PageCapture } from './rows.ts';

/** Every row this module reports, as `rendered_setup_test.go` lists them. */
export async function setupRows(kit: Kit): Promise<void> {
  // The one static route reads its source from the query: Discogs's
  // page boots with Discogs's title.
  await guardedRow(kit, 'setup/boots', async (context) => {
    await kit.signIn(context, 'admin');
    const arrival = await kit.visit(context, 'set-up?service=discogs');
    const heading = SETUP_TITLES.discogs;
    const shown = await showsHeading(arrival.page, heading);
    const title = await arrival.page.title();
    const want = pageTitle(heading, kit.siteName);
    return {
      fixture: arrival.status === 200,
      property: shown && title === want,
      detail: `status ${arrival.status}; heading ${JSON.stringify(heading)} shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}`
    };
  });

  await guardedRow(kit, 'setup/non-admin', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'set-up?service=discogs', true);
    const notFound = await styledNotFound(kit, arrival, TITLES.notFound);
    const signedIn = (await context.cookies()).some((c) => c.name === SESSION_COOKIE);
    return { fixture: signedIn, property: notFound.ok, detail: `member session ${signedIn}; ${notFound.detail}` };
  });
}

/** The page's own capture-matrix states, as `rendered_setup_test.go` lists them. */
export const setupCaptures: PageCapture[] = [];
