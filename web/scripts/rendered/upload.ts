/**
 * The upload page's rendered rows. Each reaches the real server: the
 * member gate, the upload document, and the sign-in page behind it.
 * Nothing is intercepted.
 */
import { UPLOAD_TITLE } from '../../src/lib/copy/upload.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';
import { guardedRow, showsHeading, type Kit, type PageCapture } from './rows.ts';

/** Every row this module reports, as `rendered_upload_test.go` lists them. */
export async function uploadRows(kit: Kit): Promise<void> {
  // A signed-in member opens the page: it boots with its title.
  await guardedRow(kit, 'upload/boots', async (context) => {
    await kit.signIn(context, 'member');
    const arrival = await kit.visit(context, 'upload');
    const shown = await showsHeading(arrival.page, UPLOAD_TITLE);
    const title = await arrival.page.title();
    const want = pageTitle(UPLOAD_TITLE, kit.siteName);
    const header = await arrival.page.locator('.site-header').count();
    return {
      fixture: arrival.status === 200,
      property: shown && title === want && header === 1,
      detail: `status ${arrival.status}; heading shown ${shown}; title ${JSON.stringify(title)}, want ${JSON.stringify(want)}; headers ${header}`
    };
  });

  // A visitor with no session asks for the page: the member gate sends
  // them to the sign-in page with a 303, before any document loads.
  await guardedRow(kit, 'upload/signed-out', async (context) => {
    const cookies = await context.cookies();
    const arrival = await kit.visit(context, 'upload');
    const shown = await showsHeading(arrival.page, kit.siteName);
    const fromURL = new URL('upload', kit.base).href;
    const wantURL = new URL('login', kit.base).href;
    const hop = arrival.redirect;
    return {
      fixture: cookies.length === 0,
      property:
        hop !== null && hop.url === fromURL && hop.status === 303 && arrival.page.url() === wantURL && arrival.status === 200 && shown,
      detail: `cookies before ${cookies.length}; redirect ${JSON.stringify(hop)}; landed on ${arrival.page.url()} (${arrival.status}), want ${wantURL}; sign-in heading shown ${shown}`
    };
  });
}

/**
 * The page's own capture-matrix states, as `rendered_upload_test.go`
 * lists them. `upload-first-visit` is the mockup's `first-visit` scene,
 * of which this shell renders the title alone.
 */
export const uploadCaptures: PageCapture[] = [
  {
    id: 'upload-first-visit',
    async arrange(context, kit) {
      await kit.signIn(context, 'member');
      const arrival = await kit.visit(context, 'upload');
      const shown = await showsHeading(arrival.page, UPLOAD_TITLE);
      return { page: arrival.page, ok: arrival.status === 200 && shown, detail: `status ${arrival.status}; heading shown ${shown}` };
    }
  }
];
