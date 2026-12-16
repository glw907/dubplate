import type { ClientInit } from '@sveltejs/kit/hooks';
import { captureLinkToken } from '#lib/auth/link-token.js';

// Kit runs `init` before it resolves the first URL, so the token is off
// the address bar before `page.url` is ever built from it.
//
// A second link opened in a tab already on the link page changes only the
// fragment, so the browser loads nothing. It fires `popstate`, then
// `hashchange`, and kit's own `popstate` listener copies `location.href`
// into `page.url`. A listener added here is registered before kit's router
// starts, so it runs first: the token is off the address bar before kit
// reads it, and the page acts on it as on a first load.
export const init: ClientInit = () => {
  captureLinkToken();
  addEventListener('popstate', captureLinkToken);
};
