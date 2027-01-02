/**
 * Turns one picked album and the batch's answers into the
 * `create_submission` request, or into the field errors that stop it.
 * The server checks every name again (record 0065); these checks only
 * say what is wrong before a round trip.
 */
import type { NewSubmission } from '#lib/api/submissions.js';
import { API_DETAILS } from '#lib/copy/deck.js';
import type { PickedAlbum, SourceAnswer } from './picked.svelte.js';

/**
 * A field's error, keyed by the field: `source`, `store`, `artist`, `album`,
 * `year`, or a track's `artist-<n>` and `title-<n>`.
 */
export type FieldErrors = Record<string, string>;

const YEAR = /^\d{4}$/;

// The server's rule for an entered name (`create_submission` in
// `openapi.yaml`): at most 512 bytes of UTF-8, with no Unicode control
// character and no bidi control.
const MAX_NAME_BYTES = 512;
const FORBIDDEN = /[\p{Cc}\u061C\u200E\u200F\u202A-\u202E\u2066-\u2069]/u;
const encoder = new TextEncoder();

type NameField = 'artist' | 'album' | 'title';

/**
 * The deck's line for `value` as a name in `field`, or `undefined` when
 * the server would take it, so a track's refusal lands on that track's
 * own field rather than on whichever field the server's detail names.
 */
function nameError(value: string, field: NameField): string | undefined {
  if (value === '') return API_DETAILS[`blank_entered_${field}`];
  if (encoder.encode(value).length > MAX_NAME_BYTES) return API_DETAILS[`long_entered_${field}`];
  if (FORBIDDEN.test(value)) return API_DETAILS[`invalid_entered_${field}`];
  return undefined;
}

// The server's rule for a store link (`validStoreURL` in
// `internal/intake/service.go`): the text starts with `https://` exactly,
// Go's `url.Parse` takes it with a host, it holds no control byte, and it
// runs at most 2048 bytes. The checks below follow `url.Parse` on the
// authority directly, since the browser's own parser forgives forms Go
// refuses (a backslash, extra slashes) and refuses some Go takes.
const MAX_LINK_BYTES = 2048;
const CONTROL_BYTE = /[\u0000-\u001f\u007f]/;
// A `%` not followed by two hex digits, which `url.Parse` refuses outside the query.
const BAD_ESCAPE = /%(?![0-9a-fA-F]{2})/;
// Characters `url.Parse` refuses in a host (a tab or newline is already
// a control byte), and the userinfo characters it takes.
const BAD_HOST = /[\\ {}|^`[]/;
const USERINFO = /^[A-Za-z0-9\-._:~!$&'()*+,;=%@]*$/;
// The characters a host takes as they are (Go's `shouldEscape` for a host).
const HOST_PLAIN = /^[A-Za-z0-9\-_.~!$&'()*+,;=:[\]<>"]$/;

/**
 * Whether an IPv6 zone holds an escape Go's encodeZone rule refuses: one
 * other than `%25` or `%20` that stands for a character a host would
 * need escaped.
 */
function badZoneEscape(zone: string): boolean {
  for (const m of zone.matchAll(/%([0-9a-fA-F]{2})/g)) {
    const code = parseInt(m[1], 16);
    if (code === 0x25 || code === 0x20) continue;
    if (code >= 0x80 || !HOST_PLAIN.test(String.fromCharCode(code))) return true;
  }
  return false;
}

/**
 * Whether `host`, in brackets, is an IPv6 address with an optional
 * escaped zone, as Go's `url.Parse` takes it. The browser's own IPv6
 * parser judges the address, which agrees with Go's; the zone follows
 * Go's character and escape rules.
 */
function badBracketed(host: string): boolean {
  if (!host.endsWith(']')) return true;
  const inner = host.slice(1, -1);
  const z = inner.indexOf('%25');
  const addr = z === -1 ? inner : inner.slice(0, z);
  if (!addr.includes(':')) return true;
  try {
    new URL(`https://[${addr}]/`);
  } catch {
    return true;
  }
  if (z === -1) return false;
  const zone = inner.slice(z + 3);
  return zone === '' || BAD_HOST.test(zone) || BAD_ESCAPE.test(zone) || badZoneEscape(zone);
}
// In a host, an escape must be `%25` or stand for a byte of 0x80 or more.
const HOST_ESCAPE = /%(?!25|[89a-fA-F][0-9a-fA-F])/;

function linkProblem(link: string): boolean {
  if (!link.startsWith('https://') || CONTROL_BYTE.test(link)) return true;
  if (encoder.encode(link).length > MAX_LINK_BYTES) return true;
  const rest = link.slice('https://'.length);
  const end = rest.search(/[/?#]/);
  const authority = end === -1 ? rest : rest.slice(0, end);
  const at = authority.lastIndexOf('@');
  if (at !== -1 && !USERINFO.test(authority.slice(0, at))) return true;
  const hostPort = authority.slice(at + 1);
  const colon = hostPort.lastIndexOf(':');
  const close = hostPort.lastIndexOf(']');
  const host = colon > close ? hostPort.slice(0, colon) : hostPort;
  const port = colon > close ? hostPort.slice(colon + 1) : '';
  if (port !== '' && !/^\d+$/.test(port)) return true;
  if (host.startsWith('[')) return badBracketed(host) || afterQueryEscape(link);
  if (host === '' || host.includes(':') || BAD_HOST.test(host) || HOST_ESCAPE.test(host)) return true;
  return afterQueryEscape(link);
}

// Outside the query, a `%` must open an escape; `url.Parse` leaves the query raw.
function afterQueryEscape(link: string): boolean {
  const query = link.indexOf('?');
  const hash = link.indexOf('#');
  const beforeQuery = link.slice(0, query === -1 ? (hash === -1 ? link.length : hash) : query);
  const fragment = hash === -1 ? '' : link.slice(hash + 1);
  return BAD_ESCAPE.test(beforeQuery) || BAD_ESCAPE.test(fragment);
}

/**
 * The deck's line for `answer`'s store link, or empty when the server
 * would take it: a link is checked only after "Paid download", and an
 * empty one is no link at all.
 */
export function storeProblem(answer: SourceAnswer): string {
  if (answer.source !== 'bought') return '';
  const link = answer.storeURL.trim();
  if (link === '') return '';
  return linkProblem(link) ? API_DETAILS.store_url : '';
}

function check(errors: FieldErrors, key: string, value: string, field: NameField): void {
  const error = nameError(value, field);
  if (error !== undefined) errors[key] = error;
}

/** The source answer that applies to `album`: its own when it has one, else the batch's. */
export function answerFor(album: PickedAlbum, batch: SourceAnswer): SourceAnswer {
  return album.own ?? batch;
}

/**
 * The request for `album`, or the errors that keep it from being sent.
 * The store link goes only with a paid download and the note only with
 * "Other", the answers that show those fields.
 */
export function requestFor(album: PickedAlbum, batch: SourceAnswer): { request: NewSubmission } | { errors: FieldErrors } {
  const errors: FieldErrors = {};
  const answer = answerFor(album, batch);
  if (answer.source === undefined) errors.source = 'source';
  const store = storeProblem(answer);
  if (store) errors.store = store;

  const base = {
    container: album.container,
    source: answer.source ?? 'other',
    storeURL: answer.source === 'bought' ? answer.storeURL.trim() : undefined,
    sourceNote: answer.source === 'other' ? answer.note.trim() : undefined
  } as const;

  let request: NewSubmission;
  if (album.kind === 'tracks') {
    const sizes = new Map(album.files.map((f) => [f.path, f.file.size]));
    album.tracks.forEach((t, n) => {
      check(errors, `artist-${n}`, t.artist.trim(), 'artist');
      check(errors, `title-${n}`, t.title.trim(), 'title');
    });
    request = {
      ...base,
      verdictUnit: 'track',
      route: '',
      files: album.tracks.map((t) => ({
        path: t.path,
        size: sizes.get(t.path) ?? 0,
        enteredArtist: t.artist.trim(),
        enteredTitle: t.title.trim()
      }))
    };
  } else {
    const files = album.files.map((f) => ({ path: f.path, size: f.file.size }));
    if (album.kind === 'unlisted') {
      const artist = album.artist.trim();
      const title = album.album.trim();
      check(errors, 'artist', artist, 'artist');
      check(errors, 'album', title, 'album');
      const year = album.year.trim();
      const value = Number(year);
      if (year !== '' && (!YEAR.test(year) || value < 1000)) errors.year = API_DETAILS.entered_year;
      request = {
        ...base,
        verdictUnit: 'album',
        route: 'unlisted',
        files,
        enteredArtist: artist,
        enteredAlbum: title,
        enteredYear: year === '' ? undefined : value,
        enteredKind: album.enteredKind
      };
    } else {
      request = { ...base, verdictUnit: 'album', route: '', files };
    }
  }
  return Object.keys(errors).length > 0 ? { errors } : { request };
}

/**
 * The field a refused name's detail belongs to, read from the detail's
 * own name (`blank_entered_artist` and its kin), or `null` for a refusal
 * no one field owns. A track's detail names no track, so it lands on the
 * first track; {@link requestFor} applies the server's rule to every
 * track first, so only a rule the two disagree on reaches here.
 */
export function fieldOfDetail(detail: string, album: PickedAlbum): string | null {
  // A field the album's kind does not show takes no error: the refusal
  // falls through to the page's alert instead.
  if (album.kind === 'album') return null;
  const field = /^(?:blank|long|invalid)_entered_(artist|album|title)$/.exec(detail)?.[1];
  if (detail === 'entered_year') return album.kind === 'unlisted' ? 'year' : null;
  if (field === undefined) return null;
  if (album.kind === 'tracks') return field === 'album' ? null : `${field}-0`;
  return field === 'title' ? null : field;
}
