import type { ClientInit } from '@sveltejs/kit/hooks';
import { captureLinkToken } from '#lib/auth/link-token.js';

// Kit runs `init` before it resolves the first URL, so the token is off
// the address bar before `page.url` is ever built from it. A second link
// opened in a tab already on the link page changes only the fragment, so
// the browser loads nothing and fires `hashchange`; capturing again there
// lets the page act on it as on a first load.
export const init: ClientInit = () => {
  captureLinkToken();
  addEventListener('hashchange', captureLinkToken);
};
