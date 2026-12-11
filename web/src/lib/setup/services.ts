/**
 * The setup page template's data: for each picture source that needs an
 * account, its purpose line, note, steps, and fields, each field with its
 * hint and the shape `internal/tokens` checks. A new service is one entry
 * here and its strings in `#lib/copy/setup.ts`; the page renders every
 * entry the same way.
 */
import { SOURCE_TERMS } from '#lib/copy/covers.js';
import {
  FIELD_HINTS,
  FIELD_LABELS,
  REFUSED_BODIES,
  REFUSED_HEADS,
  SETUP_PURPOSES,
  SETUP_STEPS,
  SETUP_TITLES,
  STEPS_HEADINGS
} from '#lib/copy/setup.js';

/** A service with a setup page, named as the server names its source. */
export type Service = keyof typeof SETUP_TITLES;

/** A value name `set_source_token` takes. */
export type FieldName = keyof typeof FIELD_LABELS;

/** One numbered step. */
export interface Step {
  /** The step's text, in the copy module's marks. */
  text: string;
  /** Where the step's one `[link]` goes, out of dubplate and in a new tab. */
  href?: string;
  /** A value the admin types on the service's screen, shown read-only beside a copy control. */
  copy?: string;
  /** A side note in muted text. */
  note?: string;
  /** The step's gotcha, tinted as a warning. */
  warning?: string;
}

/** One field of "Connect it". */
export interface Field {
  name: FieldName;
  label: string;
  hint: string;
  /** A secret is typed into a password field, so it never shows on screen. */
  secret: boolean;
  /**
   * Whether the service shows this value hidden as dots until it is
   * revealed, so a pasted run of dots earns the dots error rather than
   * the hint. Only Spotify's Client secret does.
   */
  masked: boolean;
  /** The shape the browser checks before anything is sent; the server checks it again. */
  shape: RegExp;
}

/** Everything one setup page renders. */
export interface SetupService {
  title: string;
  purpose: string;
  /** The source's note on its terms, the same line "Covers and photos" shows. */
  terms: string;
  termsUrl: string;
  stepsHeading: string;
  steps: Step[];
  fields: Field[];
  refused: { head: string; body: string };
}

/**
 * The redirect address Spotify's form requires. dubplate never uses it;
 * it is the deck's, as Geoff entered it on 2026-12-10.
 */
export const SPOTIFY_REDIRECT = 'http://127.0.0.1:3000/callback';

// The shapes `internal/tokens` holds each value to (the spec's "A source's token" row).
const HEX_32 = /^[0-9A-Fa-f]{32}$/;
const ALNUM_40 = /^[A-Za-z0-9]{40}$/;

/** Every service with a setup page. The terms pages are the ones "Covers and photos" links. */
export const SERVICES: Record<Service, SetupService> = {
  discogs: {
    title: SETUP_TITLES.discogs,
    purpose: SETUP_PURPOSES.discogs,
    terms: SOURCE_TERMS.discogs,
    termsUrl: 'https://support.discogs.com/hc/en-us/articles/360009334593',
    stepsHeading: STEPS_HEADINGS.discogs,
    steps: [
      { text: SETUP_STEPS.su_dc_1, href: 'https://www.discogs.com/settings/developers' },
      { text: SETUP_STEPS.su_dc_2, warning: SETUP_STEPS.su_dc_2_warn },
      { text: SETUP_STEPS.su_dc_3 }
    ],
    fields: [{ name: 'token', label: FIELD_LABELS.token, hint: FIELD_HINTS.token, secret: true, masked: false, shape: ALNUM_40 }],
    refused: { head: REFUSED_HEADS.discogs, body: REFUSED_BODIES.discogs }
  },
  spotify: {
    title: SETUP_TITLES.spotify,
    purpose: SETUP_PURPOSES.spotify,
    terms: SOURCE_TERMS.spotify,
    termsUrl: 'https://developer.spotify.com/terms',
    stepsHeading: STEPS_HEADINGS.spotify,
    steps: [
      { text: SETUP_STEPS.su_sp_1, href: 'https://developer.spotify.com/dashboard' },
      { text: SETUP_STEPS.su_sp_2 },
      { text: SETUP_STEPS.su_sp_3 },
      { text: SETUP_STEPS.su_sp_4, copy: SPOTIFY_REDIRECT, note: SETUP_STEPS.su_sp_4_note },
      { text: SETUP_STEPS.su_sp_5 },
      { text: SETUP_STEPS.su_sp_6, note: SETUP_STEPS.su_sp_6_note },
      { text: SETUP_STEPS.su_sp_7, warning: SETUP_STEPS.su_sp_7_warn }
    ],
    fields: [
      { name: 'client_id', label: FIELD_LABELS.client_id, hint: FIELD_HINTS.client_id, secret: false, masked: false, shape: HEX_32 },
      {
        name: 'client_secret',
        label: FIELD_LABELS.client_secret,
        hint: FIELD_HINTS.client_secret,
        secret: true,
        masked: true,
        shape: HEX_32
      }
    ],
    refused: { head: REFUSED_HEADS.spotify, body: REFUSED_BODIES.spotify }
  }
};

/** Whether `name` is a service with a setup page. */
export function isService(name: string): name is Service {
  return Object.hasOwn(SERVICES, name);
}

// The characters a password field shows in place of a hidden value, as
// Spotify's dashboard and the browsers draw them.
const DOTS = /^[•●∙·*]+$/;

/** Why the browser refuses a field's value before sending it, or null when its shape is right. */
export type ShapeProblem = 'dots' | 'shape' | null;

/** Checks one value, already trimmed, against `field`'s shape. */
export function shapeProblem(field: Field, value: string): ShapeProblem {
  if (field.shape.test(value)) return null;
  return field.masked && DOTS.test(value) ? 'dots' : 'shape';
}
