/**
 * The "Covers and photos" page's rendered rows. Each reaches the real
 * server: the admin gate, the page's document, and the styled not-found
 * document the gate answers anyone else with. Nothing is intercepted.
 */
import { COVERS_TITLE } from '../../src/lib/copy/covers.ts';
import { TITLES } from '../../src/lib/copy/deck.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { SESSION_COOKIE, guardedRow, showsHeading, styledNotFound, type Kit, type PageCapture } from './rows.ts';

/** Every row this module reports, as `rendered_covers_test.go` lists them. */
export async function coversRows(kit: Kit): Promise<void> {
  await guardedRow(kit, 'covers/boots', async (context) => {
    await kit.signIn(context, 'admin');
    const arrival = await kit.visit(context, 'covers-and-photos');
    const shown = await showsHeading(arrival.page, COVERS_TITLE);
    const title = await arrival.page.title();
    const want = pageTitle(COVERS_TITLE, kit.siteName);
    return {
      fixture: arrival.status === 200,
      property: shown && title === want,
      detail: `status ${arrival.status}; heading shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}`
    };
  });

  // A signed-in member who is no admin meets the styled 404, and the
  // page's own title never renders.
  await guardedRow(kit, 'covers/non-admin', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'covers-and-photos', true);
    const notFound = await styledNotFound(kit, arrival, TITLES.notFound);
    const leaked = await arrival.page.getByText(COVERS_TITLE).count();
    return {
      fixture: (await context.cookies()).some((c) => c.name === SESSION_COOKIE),
      property: notFound.ok && leaked === 0,
      detail: `${notFound.detail}; page title rendered ${leaked} times`
    };
  });
}

/** The page's own capture-matrix states, as `rendered_covers_test.go` lists them. */
export const coversCaptures: PageCapture[] = [];
