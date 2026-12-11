/**
 * What a member picked and has not yet sent: each folder or .zip is one
 * album, and the loose files of one pick or drop are one album together
 * (deck `drop_hint`). A {@link PickedAlbum} holds the album's files and
 * every answer the page asks about it before upload.
 */
import type { Source } from '#lib/api/submissions.js';

/** How an album goes in: "Add as" (deck `kind_*`). */
export type Kind = 'album' | 'unlisted' | 'tracks';

/** One picked file and its path inside its album, as the manifest names it. */
export interface PickedFile {
  path: string;
  file: File;
}

/** A track's names, as "Name each track" holds them. */
export interface TrackNames {
  path: string;
  artist: string;
  title: string;
}

// The music extensions the server reads as audio (`internal/intake/gate/policy.go`):
// separate tracks send these alone, since the server refuses an extra there.
const AUDIO = ['.flac', '.mp3', '.m4a', '.ogg', '.opus', '.wav', '.aiff'];

/** A file name's extension, lower case with its dot, or empty. */
export function extensionOf(name: string): string {
  const dot = name.lastIndexOf('.');
  return dot <= 0 ? '' : name.slice(dot).toLowerCase();
}

function isAudio(path: string): boolean {
  return AUDIO.includes(extensionOf(path));
}

function isZip(name: string): boolean {
  return extensionOf(name) === '.zip';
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

  kind = $state<Kind>('album');
  /** Whether this album answers the source question for itself. */
  ownSource = $state(false);
  source = $state<Source | undefined>();
  storeURL = $state('');
  note = $state('');
  artist = $state('');
  album = $state('');
  year = $state('');
  tracks = $state<TrackNames[]>([]);

  constructor(name: string, container: 'files' | 'zip', files: PickedFile[]) {
    this.name = name;
    this.container = container;
    this.files = files;
    this.size = files.reduce((sum, f) => sum + f.file.size, 0);
    this.audio = files.filter((f) => isAudio(f.path));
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

/** `name` without its extension. */
export function withoutExtension(name: string): string {
  const ext = extensionOf(name);
  return ext ? name.slice(0, -ext.length) : name;
}

/**
 * The albums one pick makes, in the order the pick lists them. A file
 * the folder picker returns carries its folder in `webkitRelativePath`,
 * and each top folder becomes one album with paths inside it; each .zip
 * is its own album; every other loose file joins one album named for the
 * first of them, placed where that first file was.
 */
export function albumsFromFiles(files: File[]): PickedAlbum[] {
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
  return [...groups.values()].map((g) => new PickedAlbum(g.name, g.container, g.files));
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
      if (file !== null) into.push(file);
      else await folderFiles(entry as FileSystemDirectoryEntry, `${prefix}${entry.name}/`, into);
    }
  }
}

/**
 * The albums one drop makes, by {@link albumsFromFiles}' rules. A dropped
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
  const albums: PickedAlbum[] = [];
  const loose: File[] = [];
  for (const { entry, file } of entries) {
    if (entry?.isDirectory) {
      const files: PickedFile[] = [];
      await folderFiles(entry as FileSystemDirectoryEntry, '', files);
      if (files.length > 0) albums.push(new PickedAlbum(entry.name, 'files', files));
    } else if (file !== null) {
      loose.push(file);
    }
  }
  return [...albums, ...albumsFromFiles(loose)];
}
