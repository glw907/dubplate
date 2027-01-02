/**
 * What a member picked and has not yet sent: each folder or .zip is one
 * album, and the loose files of one pick or drop are one album together
 * (deck `drop_hint`). A {@link PickedAlbum} holds the album's files and
 * every answer the page asks about it before upload.
 */
import type { EnteredKind } from '#lib/api/queue.js';
import type { Source } from '#lib/api/submissions.js';
import { albumFromName, extensionOf, trackFromName, withoutExtension } from './names.js';

/** How an album goes in: "Add as" (deck `kind_*`). */
export type Kind = 'album' | 'unlisted' | 'tracks';

/** One picked file and its path inside its album, as the manifest names it. */
export interface PickedFile {
  path: string;
  file: File;
}

/**
 * One answer to the source question: the batch's, or an album's own.
 * A class, so a page can pass it down and bind into it without owning a
 * proxy across components.
 */
export class SourceAnswer {
  source = $state<Source | undefined>();
  storeURL = $state('');
  note = $state('');

  /** A copy of `other`, the starting point for an album's own answer. */
  static from(other: SourceAnswer): SourceAnswer {
    const copy = new SourceAnswer();
    copy.source = other.source;
    copy.storeURL = other.storeURL;
    copy.note = other.note;
    return copy;
  }
}

/**
 * A track's names, as "Name each track" holds them. `named` keeps what
 * the file name gave, so the tags replace only a field the member left
 * as it was.
 */
export class TrackNames {
  readonly path: string;
  readonly named: { artist: string; title: string };
  artist = $state('');
  title = $state('');

  constructor(path: string) {
    this.path = path;
    this.named = trackFromName(path);
    this.artist = this.named.artist;
    this.title = this.named.title;
  }
}

// The music extensions the server reads as audio (`internal/intake/gate/policy.go`):
// separate tracks send these alone, since the server refuses an extra there.
const AUDIO = ['.flac', '.mp3', '.m4a', '.ogg', '.opus', '.wav', '.aiff'];

function isAudio(path: string): boolean {
  return AUDIO.includes(extensionOf(path));
}

function isZip(name: string): boolean {
  return extensionOf(name) === '.zip';
}

// Files an operating system leaves beside music (macOS's AppleDouble
// `._` twins and folder cache, Windows's thumbnails and folder settings),
// which are never part of an album.
const JUNK = /^(\._.*|\.DS_Store|Thumbs\.db|desktop\.ini)$/i;

function isJunk(path: string): boolean {
  return JUNK.test(path.slice(path.lastIndexOf('/') + 1));
}

let nextId = 0;

/** One album on the "Ready to upload" list. */
export class PickedAlbum {
  readonly id = `picked-${++nextId}`;
  readonly name: string;
  readonly container: 'files' | 'zip';
  readonly files: PickedFile[];
  readonly size: number;
  /** The files separate tracks send: the music files alone. */
  readonly audio: PickedFile[];

  /** What the album's own name gave its unlisted names, for the tags to replace while untouched. */
  readonly named: { artist: string; album: string };
  /** Each music file's names, filled from its file name at once and from its tags once read. */
  readonly tracks: TrackNames[];

  /** Settles once the album's tags are read; Upload waits for it. */
  ready: Promise<void> = Promise.resolve();

  kind = $state<Kind>('album');
  /** The album's own source answer, which applies once `ownSource` is set. */
  own = $state<SourceAnswer | null>(null);
  artist = $state('');
  album = $state('');
  year = $state('');
  /** The kind of album the member says it is, or undefined until they pick one. */
  enteredKind = $state<EnteredKind>();

  constructor(name: string, container: 'files' | 'zip', picked: PickedFile[]) {
    const files = picked.filter((f) => !isJunk(f.path));
    this.name = name;
    this.container = container;
    this.files = files;
    this.size = files.reduce((sum, f) => sum + f.file.size, 0);
    this.audio = files.filter((f) => isAudio(f.path));
    this.named = albumFromName(name);
    this.artist = this.named.artist;
    this.album = this.named.album;
    this.tracks = container === 'files' ? this.audio.map((f) => new TrackNames(f.path)) : [];
  }

  /** Whether this album answers the source question for itself. */
  get ownSource(): boolean {
    return this.own !== null;
  }

  /** Whether "Separate tracks" can apply: loose music files, never a .zip, whose contents the page cannot name. */
  get canSplit(): boolean {
    return this.container === 'files' && this.audio.length > 0;
  }
}

function folderName(file: File): string | null {
  const rel = file.webkitRelativePath;
  const slash = rel.indexOf('/');
  return slash > 0 ? rel.slice(0, slash) : null;
}

/**
 * The albums one pick makes, in the order the pick lists them. A file
 * the folder picker returns carries its folder in `webkitRelativePath`,
 * and each top folder becomes one album with paths inside it; each .zip
 * is its own album; every other loose file joins one album named for the
 * first of them, placed where that first file was.
 */
export function albumsFromFiles(picked: File[]): PickedAlbum[] {
  const files = picked.filter((f) => !isJunk(f.webkitRelativePath || f.name));
  const groups = new Map<string, { name: string; container: 'files' | 'zip'; files: PickedFile[] }>();
  const LOOSE = 'loose';
  for (const file of files) {
    const folder = folderName(file);
    if (folder !== null) {
      const group = groups.get(`dir:${folder}`) ?? { name: folder, container: 'files', files: [] };
      group.files.push({ path: file.webkitRelativePath.slice(folder.length + 1), file });
      groups.set(`dir:${folder}`, group);
    } else if (isZip(file.name)) {
      groups.set(`zip:${groups.size}`, { name: file.name, container: 'zip', files: [{ path: file.name, file }] });
    } else {
      const group = groups.get(LOOSE) ?? { name: withoutExtension(file.name), container: 'files', files: [] };
      group.files.push({ path: file.name, file });
      groups.set(LOOSE, group);
    }
  }
  return [...groups.values()].map((g) => new PickedAlbum(g.name, g.container, g.files)).filter((a) => a.files.length > 0);
}

function entryFile(entry: FileSystemFileEntry): Promise<File> {
  return new Promise((resolve, reject) => entry.file(resolve, reject));
}

function readBatch(reader: FileSystemDirectoryReader): Promise<FileSystemEntry[]> {
  return new Promise((resolve, reject) => reader.readEntries(resolve, reject));
}

// `readEntries` answers in batches and an empty one at the end, so it is
// read until empty. A batch's files are fetched together, in their order.
async function folderFiles(dir: FileSystemDirectoryEntry, prefix: string, into: PickedFile[]): Promise<void> {
  const reader = dir.createReader();
  for (let batch = await readBatch(reader); batch.length > 0; batch = await readBatch(reader)) {
    const files = await Promise.all(
      batch.map(async (entry) =>
        entry.isDirectory ? null : { path: `${prefix}${entry.name}`, file: await entryFile(entry as FileSystemFileEntry) }
      )
    );
    for (const [n, entry] of batch.entries()) {
      const file = files[n];
      if (file !== null) {
        if (!isJunk(file.path)) into.push(file);
      }
      else await folderFiles(entry as FileSystemDirectoryEntry, `${prefix}${entry.name}/`, into);
    }
  }
}

/**
 * The albums one drop makes, by {@link albumsFromFiles}' rules and in
 * the drop's order. A dropped
 * folder is walked through its entry; a drop that carries no entries (a
 * browser without the entry API, or a drop built by script) is read as
 * loose files. The entries are taken before the first await, since the
 * drop's data is gone once its event returns.
 */
export async function albumsFromDrop(data: DataTransfer): Promise<PickedAlbum[]> {
  const entries = Array.from(data.items)
    .filter((item) => item.kind === 'file')
    .map((item) => ({ entry: item.webkitGetAsEntry?.() ?? null, file: item.getAsFile() }));
  if (entries.length === 0 || entries.some((e) => e.entry === null)) {
    return albumsFromFiles(Array.from(data.files));
  }
  // Folders and loose files keep the drop's order; the loose files form
  // their album where the first of them was.
  const albums: (PickedAlbum | 'loose')[] = [];
  const loose: File[] = [];
  for (const { entry, file } of entries) {
    if (entry?.isDirectory) {
      const files: PickedFile[] = [];
      await folderFiles(entry as FileSystemDirectoryEntry, '', files);
      if (files.length > 0) albums.push(new PickedAlbum(entry.name, 'files', files));
    } else if (file !== null) {
      if (loose.length === 0) albums.push('loose');
      loose.push(file);
    }
  }
  return albums.flatMap((a) => (a === 'loose' ? albumsFromFiles(loose) : [a]));
}
