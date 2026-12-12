/**
 * Whether the page runs on an iPhone or iPad, where the file picker has
 * no folder choice and opens the Files app. iPadOS asks for desktop
 * pages and names itself a Mac, so a Mac with a touch screen counts too.
 */
export function isAppleTouch(nav: Navigator = navigator): boolean {
  return /iPhone|iPad|iPod/.test(nav.userAgent) || (/Macintosh/.test(nav.userAgent) && nav.maxTouchPoints > 1);
}
