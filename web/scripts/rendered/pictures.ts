/**
 * The picture rows of an upload's row. None exists until the pages that
 * show pictures land; `rendered_pictures_test.go` lists none.
 */
import type { Kit, PageCapture } from './rows.ts';

/** Every row this module reports, as `rendered_pictures_test.go` lists them. */
export async function picturesRows(_kit: Kit): Promise<void> {}

/** The page's own capture-matrix states, as `rendered_pictures_test.go` lists them. */
export const picturesCaptures: PageCapture[] = [];
