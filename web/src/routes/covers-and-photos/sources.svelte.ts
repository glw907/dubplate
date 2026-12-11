/**
 * The controller behind "Covers and photos": the four picture-source
 * settings (`internal/pictures/config.go`) and whether each source that
 * takes a token has one, read together, and the writes a move or a
 * switch makes. A write saves at once with `set_setting` and needs no
 * fresh sign-in, since no picture setting is sensitive.
 */
import { listSettings, setSetting } from '#lib/api/v1.js';
import { listSourceTokens, type SourceToken } from '#lib/api/tokens.js';
import type { Failure } from '#lib/api/request.js';
import type { AdminPageStatus, Notice } from '#lib/admin/admin-list.svelte.js';
import { clearAnnouncements } from '#lib/announcer.svelte.js';
import { announceFeedback, failureFeedback, isSignedOut, needsReauthentication } from '#lib/feedback.js';
import { SOURCE_NAMES } from '#lib/copy/covers.js';

/** The kind of picture an order list ranks. */
export type Kind = 'cover' | 'photo';

/** A source the page knows how to name and describe. */
export type Source = keyof typeof SOURCE_NAMES;

/** One row of an order list. */
export interface OrderRow {
  source: Source;
  on: boolean;
  /** For a source that takes a token, whether one is saved; null for any other. */
  connected: boolean | null;
}

/** One row of "Sources and their terms". */
export interface TermsRow {
  source: Source;
  connected: boolean | null;
  /** The source's terms page, or null for uploaded files, which have none. */
  terms: string | null;
}

const KEYS: Record<Kind, { order: string; on: string }> = {
  cover: { order: 'DUBPLATE_PICTURES_COVER_ORDER', on: 'DUBPLATE_PICTURES_COVER_SOURCES' },
  photo: { order: 'DUBPLATE_PICTURES_PHOTO_ORDER', on: 'DUBPLATE_PICTURES_PHOTO_SOURCES' }
};

// Each kind's sources in the server's default order, which is where a
// name an order's value omits ranks.
const CATALOG: Record<Kind, readonly Source[]> = {
  cover: ['cover_art_archive', 'files', 'discogs', 'deezer', 'spotify'],
  photo: ['wikimedia_commons', 'discogs', 'deezer', 'spotify']
};

// A source that takes a token is listed only when `list_source_tokens`
// names it, so Spotify appears once the server knows it. That holds only
// while the token set and the picture settings' closed set
// (`internal/pictures/config.go`) gain a source together: a source the
// token list names and the settings refuse would make every write here
// refused.
const TOKEN_SOURCES: readonly Source[] = ['discogs', 'spotify'];

// Each source's terms page, from `docs/research/2026-12-09-picture-sources.md`,
// in the terms list's order.
const TERMS: ReadonlyArray<readonly [Source, string | null]> = [
  ['cover_art_archive', 'https://musicbrainz.org/doc/Cover_Art_Archive'],
  ['files', null],
  ['wikimedia_commons', 'https://commons.wikimedia.org/wiki/Commons:Reusing_content_outside_Wikimedia'],
  ['discogs', 'https://support.discogs.com/hc/en-us/articles/360009334593'],
  ['deezer', 'https://developers.deezer.com/termsofuse'],
  ['spotify', 'https://developer.spotify.com/terms']
];

/** The names a comma-joined list value holds, in order, each once. */
function names(value: string | undefined): string[] {
  if (!value) return [];
  return [...new Set(value.split(',').filter((name) => name !== ''))];
}

/** The rune-backed state and writes {@link createSources} returns. */
export interface Sources {
  readonly status: AdminPageStatus;
  readonly unreachableMessage: string;
  /** Always false: a write's yes is the new value, so no re-read follows it. */
  readonly refreshFailed: boolean;
  readonly notice: Notice | null;
  readonly busy: boolean;
  /** Every listed source once, in the terms list's order. */
  readonly terms: TermsRow[];
  /** The sources the server lists for `kind`, in the order a walk asks them. */
  rows(kind: Kind): OrderRow[];
  /** Whether the page lists `source`, so a line may name it. */
  lists(source: string): source is Source;
  load(): Promise<void>;
  /**
   * Swaps `source` with its neighbour above (`-1`) or below (`1`) in
   * `kind`'s order, and answers whether the server saved it. A press while
   * another write is in flight saves nothing.
   */
  move(kind: Kind, source: Source, step: -1 | 1): Promise<boolean>;
  /** Turns `source` on or off for `kind`, and answers whether the server saved it. */
  use(kind: Kind, source: Source, on: boolean): Promise<boolean>;
  /** Whether `source` has a token saved, for a source that takes one. */
  connected(source: Source): boolean | null;
}

/** Builds the page's controller; nothing is read until {@link Sources.load}. */
export function createSources(): Sources {
  let status = $state<AdminPageStatus>('loading');
  let unreachableMessage = $state('');
  let notice = $state.raw<Notice | null>(null);
  let busy = $state(false);
  let values = $state.raw<Record<string, string | undefined>>({});
  let accounts = $state.raw<SourceToken[]>([]);

  // Whether each source the server names in `list_source_tokens` has a token saved.
  const saved = $derived(new Map(accounts.map((account) => [account.source, account.set])));

  function connected(source: Source): boolean | null {
    return TOKEN_SOURCES.includes(source) ? (saved.get(source) ?? false) : null;
  }

  function lists(source: string): source is Source {
    return Object.hasOwn(SOURCE_NAMES, source) && (!TOKEN_SOURCES.includes(source as Source) || saved.has(source));
  }

  function listedFor(kind: Kind): Source[] {
    const catalog = CATALOG[kind];
    const named = names(values[KEYS[kind].order]).filter((name): name is Source => (catalog as readonly string[]).includes(name));
    return [...named, ...catalog.filter((source) => !named.includes(source))].filter(lists);
  }

  // Each kind's listed order, derived once per change of the settings or the token state.
  const listedBy = $derived({ cover: listedFor('cover'), photo: listedFor('photo') });

  function listed(kind: Kind): Source[] {
    return [...listedBy[kind]];
  }

  const rowsBy = $derived(
    Object.fromEntries(
      (['cover', 'photo'] as const).map((kind) => {
        const on = names(values[KEYS[kind].on]);
        return [kind, listedBy[kind].map((source) => ({ source, on: on.includes(source), connected: connected(source) }))];
      })
    ) as Record<Kind, OrderRow[]>
  );

  function rows(kind: Kind): OrderRow[] {
    return rowsBy[kind];
  }

  const terms = $derived(
    TERMS.filter(([source]) => lists(source)).map(([source, url]) => ({ source, connected: connected(source), terms: url }))
  );

  function fail(failure: Failure): void {
    if (failure.kind === 'refused' && failure.code === 'forbidden') {
      status = 'refused';
    } else if (isSignedOut(failure)) {
      status = 'signedOut';
    } else {
      const feedback = failureFeedback(failure);
      unreachableMessage = feedback.text;
      status = 'unreachable';
      announceFeedback(feedback);
    }
  }

  async function load(): Promise<void> {
    status = 'loading';
    const [settings, sourceAccounts] = await Promise.all([listSettings(), listSourceTokens()]);
    if (settings.kind !== 'ok') return fail(settings);
    if (sourceAccounts.kind !== 'ok') return fail(sourceAccounts);
    values = Object.fromEntries(settings.value.map((setting) => [setting.key, setting.value]));
    accounts = sourceAccounts.value.tokens;
    status = 'ok';
  }

  // A refusal leaves the lists as they were and says why; a signed-out
  // answer hands the page to the shell's sign-in state.
  async function write(key: string, value: string): Promise<boolean> {
    if (busy) return false;
    busy = true;
    notice = null;
    clearAnnouncements();
    try {
      const result = await setSetting(key, value);
      if (result.kind === 'ok') {
        values = { ...values, [key]: value };
        return true;
      }
      if (isSignedOut(result)) {
        status = 'signedOut';
        return false;
      }
      const feedback = failureFeedback(result);
      const retry = async (): Promise<void> => {
        await write(key, value);
      };
      notice = { ...feedback, reauthenticate: needsReauthentication(result) ? { retry } : null };
      announceFeedback(feedback);
      return false;
    } finally {
      busy = false;
    }
  }

  // A write keeps, after the listed names, each name the stored value
  // held that the page doesn't list, so it never drops a source it can't show.
  function joined(kind: Kind, key: string, written: Source[]): string {
    const shown = listed(kind);
    const kept = names(values[key]).filter((name) => !shown.includes(name as Source));
    return [...written, ...kept].join(',');
  }

  async function move(kind: Kind, source: Source, step: -1 | 1): Promise<boolean> {
    const order = listed(kind);
    const from = order.indexOf(source);
    const to = from + step;
    if (from < 0 || to < 0 || to >= order.length) return false;
    [order[from], order[to]] = [order[to], order[from]];
    return write(KEYS[kind].order, joined(kind, KEYS[kind].order, order));
  }

  async function use(kind: Kind, source: Source, on: boolean): Promise<boolean> {
    const current = names(values[KEYS[kind].on]);
    const next = listed(kind).filter((name) => (name === source ? on : current.includes(name)));
    return write(KEYS[kind].on, joined(kind, KEYS[kind].on, next));
  }

  return {
    get status() {
      return status;
    },
    get unreachableMessage() {
      return unreachableMessage;
    },
    get refreshFailed() {
      return false;
    },
    get notice() {
      return notice;
    },
    get busy() {
      return busy;
    },
    get terms() {
      return terms;
    },
    rows,
    lists,
    connected,
    load,
    move,
    use
  };
}
