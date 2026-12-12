/**
 * Reads a FLAC file's Vorbis comments in the browser, from slices of the
 * file only, so a 50 MB track costs a few small reads.
 *
 * The layout is the FLAC format's (RFC 9639): the four bytes `fLaC`,
 * then metadata blocks, each a four-byte header (a last-block bit, a
 * seven-bit type, a 24-bit big-endian length) and its body. Type 4 is
 * the Vorbis comment block, whose fields are little-endian: a vendor
 * string's length and bytes, a comment count, then each comment's
 * length and its `NAME=value` bytes.
 */

const MAGIC = 'fLaC';
const VORBIS_COMMENT = 4;
// A comment block past this size is not one a page should read whole.
const MAX_COMMENT_BLOCK = 1 << 20;
// A file this many blocks deep is not a FLAC file the page should keep reading.
const MAX_BLOCKS = 64;

async function bytes(file: Blob, start: number, length: number): Promise<Uint8Array> {
  return new Uint8Array(await file.slice(start, start + length).arrayBuffer());
}

/**
 * Every comment the file's Vorbis comment block holds, the names upper
 * case and the first value of a repeated name kept. A file that is not
 * FLAC, has no comment block, or is cut short answers an empty map.
 */
export async function vorbisComments(file: Blob): Promise<Map<string, string>> {
  const comments = new Map<string, string>();
  const head = await bytes(file, 0, 4);
  if (String.fromCharCode(...head) !== MAGIC) return comments;
  let offset = 4;
  for (let n = 0; n < MAX_BLOCKS; n++) {
    const header = await bytes(file, offset, 4);
    if (header.length < 4) return comments;
    const last = (header[0] & 0x80) !== 0;
    const type = header[0] & 0x7f;
    const length = (header[1] << 16) | (header[2] << 8) | header[3];
    if (type === VORBIS_COMMENT) {
      if (length > MAX_COMMENT_BLOCK) return comments;
      return readComments(await bytes(file, offset + 4, length), comments);
    }
    if (last) return comments;
    offset += 4 + length;
  }
  return comments;
}

function readComments(block: Uint8Array, into: Map<string, string>): Map<string, string> {
  const view = new DataView(block.buffer, block.byteOffset, block.byteLength);
  const decoder = new TextDecoder();
  let at = 0;
  const u32 = (): number | null => {
    if (at + 4 > block.length) return null;
    const v = view.getUint32(at, true);
    at += 4;
    return v;
  };
  const vendor = u32();
  if (vendor === null) return into;
  at += vendor;
  const count = u32();
  if (count === null) return into;
  for (let i = 0; i < count; i++) {
    const length = u32();
    if (length === null || at + length > block.length) return into;
    const text = decoder.decode(block.subarray(at, at + length));
    at += length;
    const eq = text.indexOf('=');
    if (eq <= 0) continue;
    const name = text.slice(0, eq).toUpperCase();
    if (!into.has(name)) into.set(name, text.slice(eq + 1));
  }
  return into;
}

const PICTURE = 6;
const FRONT_COVER = 3;
// A picture block past this size is not one the page reads for a 56 px sleeve.
const MAX_PICTURE_BLOCK = 16 << 20;

/**
 * The image of the file's first front-cover picture block (type 6,
 * picture type 3), as a typed blob, or null when the file is not FLAC,
 * holds no front cover, or is cut short. The block's fields are
 * big-endian: the picture type, the MIME type's length and bytes, the
 * description's length and bytes, four sizes, and the data's length and
 * bytes.
 */
export async function frontPicture(file: Blob): Promise<Blob | null> {
  const head = await bytes(file, 0, 4);
  if (String.fromCharCode(...head) !== MAGIC) return null;
  let offset = 4;
  for (let n = 0; n < MAX_BLOCKS; n++) {
    const header = await bytes(file, offset, 4);
    if (header.length < 4) return null;
    const last = (header[0] & 0x80) !== 0;
    const type = header[0] & 0x7f;
    const length = (header[1] << 16) | (header[2] << 8) | header[3];
    if (type === PICTURE && length <= MAX_PICTURE_BLOCK) {
      const picture = readPicture(await bytes(file, offset + 4, length));
      if (picture !== null) return picture;
    }
    if (last) return null;
    offset += 4 + length;
  }
  return null;
}

function readPicture(block: Uint8Array): Blob | null {
  const view = new DataView(block.buffer, block.byteOffset, block.byteLength);
  let at = 0;
  const u32 = (): number | null => {
    if (at + 4 > block.length) return null;
    const v = view.getUint32(at);
    at += 4;
    return v;
  };
  if (u32() !== FRONT_COVER) return null;
  const mimeLength = u32();
  if (mimeLength === null || at + mimeLength > block.length) return null;
  const mime = new TextDecoder().decode(block.subarray(at, at + mimeLength));
  at += mimeLength;
  const descLength = u32();
  if (descLength === null) return null;
  at += descLength + 16;
  const dataLength = u32();
  if (dataLength === null || at + dataLength > block.length) return null;
  return new Blob([block.slice(at, at + dataLength)], { type: mime });
}
