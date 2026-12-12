/**
 * The album's own picture for its sleeve while the server has none: a
 * loose `cover`, `folder`, or `front` image, in that order (Navidrome's
 * file order), or else the first FLAC's front picture block. It is drawn
 * through `createImageBitmap` onto a 112 px square canvas and answered as
 * a `data:` URL, since the page's policy admits `data:` images and never
 * `blob:`. A .zip answers null: the page never opens one.
 */
import { frontPicture } from './flac-tags.js';
import { extensionOf } from './names.js';
import type { PickedFile } from './picked.svelte.js';

const SIDE = 112;
const NAMES = ['cover', 'folder', 'front'];
const IMAGES = ['.jpg', '.jpeg', '.png', '.webp'];

function stem(path: string): string {
  const name = path.slice(path.lastIndexOf('/') + 1);
  const dot = name.lastIndexOf('.');
  return (dot > 0 ? name.slice(0, dot) : name).toLowerCase();
}

/** The loose image the album's files name as its cover, by {@link NAMES}' order. */
function looseCover(files: PickedFile[]): File | null {
  const images = files.filter((f) => IMAGES.includes(extensionOf(f.path)));
  for (const name of NAMES) {
    const hit = images.find((f) => stem(f.path) === name);
    if (hit) return hit.file;
  }
  return null;
}

/** `image` drawn to cover a {@link SIDE} px square, as a JPEG `data:` URL. */
async function drawn(image: Blob): Promise<string> {
  const bitmap = await createImageBitmap(image);
  try {
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = SIDE;
    const context = canvas.getContext('2d');
    if (context === null) throw new Error('no 2d context');
    const scale = SIDE / Math.min(bitmap.width, bitmap.height);
    const w = bitmap.width * scale;
    const h = bitmap.height * scale;
    context.drawImage(bitmap, (SIDE - w) / 2, (SIDE - h) / 2, w, h);
    return canvas.toDataURL('image/jpeg', 0.85);
  } finally {
    bitmap.close();
  }
}

/**
 * The album's own sleeve picture as a `data:` URL, or null when it has
 * none the page can read. A file that fails to read or decode costs the
 * picture and nothing else.
 */
export async function sleeveArt(container: 'files' | 'zip', files: PickedFile[]): Promise<string | null> {
  if (container === 'zip') return null;
  try {
    const loose = looseCover(files);
    if (loose) return await drawn(loose);
    const first = [...files].sort((a, b) => a.path.localeCompare(b.path)).find((f) => extensionOf(f.path) === '.flac');
    const picture = first ? await frontPicture(first.file) : null;
    return picture ? await drawn(picture) : null;
  } catch {
    return null;
  }
}
