/**
 * The page's uploads: each album `create_submission` accepted, with the
 * files to send under the ids it answered. The upload button fills it,
 * and the sending side (tus, progress, and the verdicts) drives each
 * entry from there.
 */
import type { CreatedSubmission } from '#lib/api/submissions.js';
import type { Kind, PickedAlbum } from './picked.svelte.js';

/** One file to send: the picked bytes and the id the server reserved for them. */
export interface UploadFile {
  path: string;
  fileId: string;
  file: File;
}

/** One created submission, as the list shows it. */
export interface Upload {
  submissionId: string;
  /** The album's name as the member saw it on the list before upload. */
  name: string;
  kind: Kind;
  /** The names entered for Unlisted music, or empty for an album the server names. */
  artist: string;
  album: string;
  files: UploadFile[];
}

class Uploads {
  list = $state<Upload[]>([]);

  /**
   * Records `picked` as created by `created`. Each file the server named
   * is paired with the picked file at the same path; a path the server
   * answered that the page never picked cannot happen, and is dropped.
   */
  add(picked: PickedAlbum, created: CreatedSubmission): void {
    const byPath = new Map(picked.files.map((f) => [f.path, f.file]));
    const files: UploadFile[] = [];
    for (const { path, fileId } of created.files) {
      const file = byPath.get(path);
      if (file) files.push({ path, fileId, file });
    }
    const named = picked.kind === 'unlisted';
    this.list.push({
      submissionId: created.submissionId,
      name: picked.name,
      kind: picked.kind,
      artist: named ? picked.artist.trim() : '',
      album: named ? picked.album.trim() : '',
      files
    });
  }
}

/** The page's one upload list. */
export const uploads = new Uploads();
