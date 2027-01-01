/**
 * Deck coverage: the string deck's own checks.
 *
 * 1. Every outcome value `internal/auth/handlers.go`
 *    answers with has a line in the deck's outcome
 *    dictionary, read from the Go source itself so a renamed or
 *    added outcome constant surfaces here rather than silently
 *    shipping with no copy.
 * 1b. Every `Detail<Name>` constant in `internal/ops/details.go` has a line
 *    in `API_DETAILS`, and every wire `Code` in `internal/ops/errors.go` has
 *    one in `API_REFUSALS`, so an error detail or code the server can answer
 *    never ships with no copy.
 * 2. No string any copy module exports (`deck.ts` and every page's own
 *    module beside it under `src/lib/copy`), nor a title, carries `<`,
 *    `>`, `&`, a straight apostrophe (U+0027), or a straight double
 *    quote (U+0022).
 * 3. No sign-out line claims "everywhere" or "revoked": this device's
 *    session ends, not every session.
 * 4. No `{@html` anywhere in `web/src`: every deck consumer renders
 *    by text interpolation.
 */
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { stripComments } from './g1.ts';
import { fail, isMainModule, walk } from './lib.ts';
import * as deck from '../../src/lib/copy/deck.ts';
import { MEMBER_STATE } from '../../src/lib/copy/memberstate.ts';
import { DECIDE } from '../../src/lib/copy/decide.ts';
import { REPORT } from '../../src/lib/copy/report.ts';
import { WAITING } from '../../src/lib/copy/waiting.ts';
import * as playback from '../../src/lib/copy/playback.ts';
import {
  API_DETAILS,
  API_REFUSALS,
  AUTH_OUTCOMES,
  SIGN_OUT_CONTROL,
  TITLES,
  unknownAddressLine
} from '../../src/lib/copy/deck.ts';
import { pageTitle } from '../../src/lib/copy/title.ts';

const SRC_ROOT = 'src';
const COPY_ROOT = join(SRC_ROOT, 'lib', 'copy');

/**
 * The modules under `src/lib/copy` that hold no copy of their own:
 * `title.ts` composes titles from the deck's strings and reads the
 * served document.
 */
const NOT_COPY = new Set(['title.ts']);

/**
 * Every copy module's export namespace, keyed by file name, read from
 * the folder itself, so a page's new module is checked without an edit
 * here.
 */
async function copyModules(): Promise<Map<string, Record<string, unknown>>> {
  const modules = new Map<string, Record<string, unknown>>();
  const names = readdirSync(COPY_ROOT)
    .filter((name) => name.endsWith('.ts') && !NOT_COPY.has(name))
    .sort();
  for (const name of names) {
    modules.set(name, (await import(pathToFileURL(join(COPY_ROOT, name)).href)) as Record<string, unknown>);
  }
  return modules;
}
const HANDLERS_PATH = join('..', 'internal', 'auth', 'handlers.go');
const DETAILS_PATH = join('..', 'internal', 'ops', 'details.go');
const ERRORS_PATH = join('..', 'internal', 'ops', 'errors.go');

/** `internal/ops/details.go`'s own `Detail<Name> Detail = "value"` declaration shape. */
const GO_DETAIL_CONST = /\bDetail[A-Za-z]+\s+Detail\s*=\s*"([^"]*)"/g;

/** `internal/ops/errors.go`'s own `Code<Name> Code = "value"` declaration shape. */
const GO_CODE_CONST = /\bCode[A-Za-z]+\s+Code\s*=\s*"([^"]*)"/g;

/** `internal/auth`'s own `outcomeX = "value"` declaration shape. */
const GO_OUTCOME_CONST = /\boutcome[A-Za-z]+\s*=\s*"([^"]*)"/g;

interface Leaf {
  key: string;
  value: string;
}

/** The page-state keys `deck.ts` declares on `TITLES`. */
const REQUIRED_TITLES = [
  'login',
  'loginSent',
  'loginLink',
  'loginLinkSignedIn',
  'loginLinkRefused',
  'members',
  'serverSettings',
  'signedOut',
  'notFound',
  'error'
];

/**
 * Every `REQUIRED_TITLES` key resolves to a non-empty `TITLES` line, and
 * the nil-contact line `unknownAddressLine(null)` renders. `deckLeaves`
 * only ever reads `TITLES.login` through `pageTitle`, so a deleted title
 * for any other page state would otherwise pass silently. The reverse
 * check catches the opposite drift: a `TITLES` key `REQUIRED_TITLES`
 * does not name, which would otherwise ship uncovered.
 */
function checkRequiredTitles(): void {
  for (const key of REQUIRED_TITLES) {
    const value = (TITLES as Record<string, string | undefined>)[key];
    if (!value) {
      fail(`deck-coverage: TITLES has no line for "${key}"`);
    }
  }
  for (const key of Object.keys(TITLES)) {
    if (!REQUIRED_TITLES.includes(key)) {
      fail(`deck-coverage: TITLES."${key}" is not in REQUIRED_TITLES; add it so the two lists cannot drift`);
    }
  }
  if (!unknownAddressLine(null)) {
    fail('deck-coverage: unknownAddressLine(null) has no line');
  }
}

/**
 * How to call each function `deck.ts` exports to reach a representative
 * line: a function's own arguments cannot be inferred from a walk, so
 * this is the one hand-kept list the walk cannot replace. `deck.ts`'s
 * own promise (every export is covered) still holds for every plain
 * string and dictionary, which {@link deckLeaves} walks generically; a
 * function `deck.ts` adds with no entry here fails instead of walking
 * past uncovered. A function inside a dictionary is keyed
 * `<export>.<field>`.
 */
const FUNCTION_SAMPLES: Record<string, () => string> = {
  unknownAddressLine: () => unknownAddressLine({ displayName: 'Root Admin', address: 'admin@example.test' }),
  memberCountLine: () => deck.memberCountLine(2),
  addedMemberLine: () => deck.addedMemberLine('New Member'),
  environmentValueLine: () => deck.environmentValueLine('4m0s'),
  nextStartLine: () => deck.nextStartLine('30'),
  settingSavedLine: () => deck.settingSavedLine('DUBPLATE_KEY', deck.SETTING_APPLY.restart),
  settingResetLine: () => deck.settingResetLine('DUBPLATE_KEY', deck.SETTING_APPLY.restart),
  saveSettingLabel: () => deck.saveSettingLabel('DUBPLATE_KEY'),
  resetSettingLabel: () => deck.resetSettingLabel('DUBPLATE_KEY'),
  removedMemberLine: () => deck.removedMemberLine('New Member'),
  demotedMemberLine: () => deck.demotedMemberLine('New Member'),
  removeControlLabel: () => deck.removeControlLabel('New Member'),
  demoteControlLabel: () => deck.demoteControlLabel('New Member'),
  confirmRemoveLine: () => deck.confirmRemoveLine('New Member'),
  confirmDemoteLine: () => deck.confirmDemoteLine('New Member'),
  usernameLine: () => playback.usernameLine('newmember'),
  serverAddressLine: () => playback.serverAddressLine('https://music.example.test'),
  confirmRemoveAppPasswordLine: () => playback.confirmRemoveAppPasswordLine('Amperfy on my phone'),
  atCapLine: () => playback.atCapLine(10),
  confirmAdminRemoveLine: () => playback.confirmAdminRemoveLine('Amperfy on my phone', 'New Member'),
  capHintLine: () => playback.capHintLine(10),
  capSavedLine: () => playback.capSavedLine('New Member'),
  weekStreamsLine: () => playback.weekStreamsLine(1200),
  removedAppPasswordLine: () => playback.removedAppPasswordLine('Amperfy on my phone', 'New Member'),
  'MEMBER_STATE.nav_name_count': () => MEMBER_STATE.nav_name_count(3),
  'MEMBER_STATE.al_count': () => MEMBER_STATE.al_count(1214),
  'MEMBER_STATE.al_shown': () => MEMBER_STATE.al_shown(50, 1214),
  'MEMBER_STATE.al_meta': () => MEMBER_STATE.al_meta('December 14', 'vinyl', null),
  'MEMBER_STATE.al_note_hint': () => MEMBER_STATE.al_note_hint('From New Member’s vinyl.'),
  'MEMBER_STATE.al_note_hint_admin': () => MEMBER_STATE.al_note_hint_admin('New Member', 'From New Member’s vinyl.'),
  'MEMBER_STATE.al_line': () => MEMBER_STATE.al_line('vinyl', 'New Member'),
  'MEMBER_STATE.al_note_count': () => MEMBER_STATE.al_note_count(375),
  'MEMBER_STATE.al_saved': () => MEMBER_STATE.al_saved('Super Ape'),
  'MEMBER_STATE.al_removed': () => MEMBER_STATE.al_removed('Super Ape'),
  'MEMBER_STATE.al_too_long': () => MEMBER_STATE.al_too_long(501),
  'MEMBER_STATE.al_none_found': () => MEMBER_STATE.al_none_found('super ape'),
  'MEMBER_STATE.pl_meta': () => MEMBER_STATE.pl_meta(24, '1 hr 38 min'),
  'MEMBER_STATE.pl_editors': () => MEMBER_STATE.pl_editors(['New Member', 'Root Admin']),
  'MEMBER_STATE.pl_owner': () => MEMBER_STATE.pl_owner('New Member'),
  'MEMBER_STATE.pl_who_named': () => MEMBER_STATE.pl_who_named('Sunday dub'),
  'MEMBER_STATE.pl_panel_head': () => MEMBER_STATE.pl_panel_head('Sunday dub'),
  'MEMBER_STATE.pl_saved': () => MEMBER_STATE.pl_saved('Sunday dub', ['New Member']),
  'MEMBER_STATE.pl_leave_q': () => MEMBER_STATE.pl_leave_q('Sunday dub', 'New Member'),
  'MEMBER_STATE.pl_leave_named': () => MEMBER_STATE.pl_leave_named('Sunday dub'),
  'MEMBER_STATE.pl_left': () => MEMBER_STATE.pl_left('Sunday dub'),
  'DECIDE.wrongCount': () => DECIDE.wrongCount(14, 12, null),
  'DECIDE.noteFor': () => DECIDE.noteFor('New Member'),
  'DECIDE.back': () => DECIDE.back('New Member'),
  'DECIDE.backHint': () => DECIDE.backHint('New Member', 30),
  'DECIDE.backBlank': () => DECIDE.backBlank('New Member'),
  'DECIDE.rejectHint': () => DECIDE.rejectHint('New Member'),
  'DECIDE.rejectBlank': () => DECIDE.rejectBlank('New Member'),
  'DECIDE.rejectAsk': () => DECIDE.rejectAsk('Super Ape'),
  'DECIDE.rejectText': () => DECIDE.rejectText('New Member'),
  'DECIDE.added': () => DECIDE.added('Super Ape'),
  'DECIDE.cancelAsk': () => DECIDE.cancelAsk('Super Ape'),
  'REPORT.track': () => REPORT.track(4, 'Mile High'),
  'REPORT.disc_track': () => REPORT.disc_track(2, 4, 'Mile High'),
  'REPORT.sent': () => REPORT.sent('Super Ape'),
  'REPORT.on_track': () => REPORT.on_track(REPORT.short_audio, 4),
  'REPORT.sent_on': () => REPORT.sent_on('December 18'),
  'REPORT.answered': () => REPORT.answered('Root Admin', 'December 18'),
  'REPORT.dismissed': () => REPORT.dismissed('Root Admin', 'December 18'),
  'REPORT.said': () => REPORT.said('Root Admin', 'It’s a live tape from 1978.'),
  'WAITING.count': () => WAITING.count(3),
  'WAITING.by': () => WAITING.by('Lee Perry'),
  'WAITING.tracks': () => WAITING.tracks(12),
  'WAITING.uploaded_by': () => WAITING.uploaded_by('New Member'),
  'WAITING.note': () => WAITING.note('It’s a live tape from 1978.'),
  'WAITING.ask': () => WAITING.ask('New Member', 'December 18'),
  'WAITING.dropped': () => WAITING.dropped('New Member', null, 'December 18'),
  'WAITING.report': () => WAITING.report('New Member', WAITING.kind_names, 'December 18'),
  'WAITING.report_track': () => WAITING.report_track('New Member', WAITING.kind_audio, 4, 'Mile High', 'December 18'),
  'WAITING.chose_release': () => WAITING.chose_release('New Member', 'Super Ape'),
  'WAITING.chose_unlisted': () => WAITING.chose_unlisted('New Member', 'Super Ape'),
  'WAITING.chose_back': () => WAITING.chose_back('New Member', 'Super Ape'),
  'WAITING.chose_reject': () => WAITING.chose_reject('New Member', 'Super Ape'),
  'WAITING.answer_field': () => WAITING.answer_field('New Member'),
  'WAITING.answer_hint': () => WAITING.answer_hint('New Member'),
  'WAITING.answer_blank': () => WAITING.answer_blank('New Member'),
  'WAITING.answered': () => WAITING.answered('New Member', 'Super Ape'),
  'WAITING.dismissed': () => WAITING.dismissed('New Member', 'Super Ape'),
  'WAITING.closed_answered': () => WAITING.closed_answered('Root Admin'),
  'WAITING.closed_dismissed': () => WAITING.closed_dismissed('Root Admin'),
  'WAITING.fix_title': () => WAITING.fix_title('Super Ape'),
  'WAITING.fix_saved': () => WAITING.fix_saved('Super Ape'),
  'WAITING.fix_wrong_count': () => WAITING.fix_wrong_count(14, 12),
  'WAITING.fix_progress': () => WAITING.fix_progress(7, 31),
  'WAITING.fix_done': () => WAITING.fix_done('Super Ape, 1976, Jamaica, Upsetter'),
  'WAITING.restarted': () => WAITING.restarted('Mile High'),
  'WAITING.drop_question': () => WAITING.drop_question('Mile High'),
  'WAITING.drop_means': () => WAITING.drop_means('Wright Family', 'New Member'),
  'WAITING.dropped_stopped': () => WAITING.dropped_stopped('Mile High'),
  'WAITING.stop_settled': () => WAITING.stop_settled('Mile High'),
  'WAITING.stop_changed': () => WAITING.stop_changed('Wright Family', 'December 17'),
  'WAITING.stop_held': () => WAITING.stop_held('Wright Family', 'Mile High'),
  'WAITING.stop_other': () => WAITING.stop_other('Mile High'),
  'WAITING.quoted': () => WAITING.quoted('Super Ape'),
  'WAITING.settled_release': () => WAITING.settled_release('Root Admin', '“Super Ape”'),
  'WAITING.settled_unlisted': () => WAITING.settled_unlisted('Root Admin', '“Super Ape”'),
  'WAITING.settled_back': () => WAITING.settled_back('Root Admin', '“Super Ape”'),
  'WAITING.settled_reject': () => WAITING.settled_reject('Root Admin', '“Super Ape”'),
  'WAITING.settled_cancelled': () => WAITING.settled_cancelled('Root Admin', '“Super Ape”'),
  'WAITING.settled_gone': () => WAITING.settled_gone('Root Admin', '“Super Ape”')
};

/**
 * The other branches of a function {@link deckLeaves} walks once, each
 * named for the branch: `memberCountLine` has a singular one (`1 member`)
 * its lone sample at `2` never exercises, so that wording could drift
 * with no leaf ever proving it still reads right.
 */
const EXTRA_FUNCTION_SAMPLES: Record<string, () => string> = {
  memberCountLine: () => deck.memberCountLine(1),
  'MEMBER_STATE.al_count(one)': () => MEMBER_STATE.al_count(1),
  'MEMBER_STATE.al_meta(no source)': () => MEMBER_STATE.al_meta('December 14', 'other', null),
  'MEMBER_STATE.al_meta(another member)': () => MEMBER_STATE.al_meta('December 14', 'other', 'New Member'),
  'MEMBER_STATE.al_line(no source)': () => MEMBER_STATE.al_line('other', 'New Member'),
  'MEMBER_STATE.pl_meta(one)': () => MEMBER_STATE.pl_meta(1, '4 min'),
  'MEMBER_STATE.pl_editors(three)': () => MEMBER_STATE.pl_editors(['New Member', 'Root Admin', 'Third Member']),
  'MEMBER_STATE.pl_saved(no editors)': () => MEMBER_STATE.pl_saved('Sunday dub', []),
  'DECIDE.wrongCount(one)': () => DECIDE.wrongCount(1, 12, null),
  'DECIDE.wrongCount(an admin)': () => DECIDE.wrongCount(14, 12, 'New Member'),
  'DECIDE.backHint(one day)': () => DECIDE.backHint('New Member', 1),
  'DECIDE.rejectAsk(no name)': () => DECIDE.rejectAsk(''),
  'WAITING.chose_release(no name)': () => WAITING.chose_release('New Member', ''),
  'WAITING.chose_reject(no name)': () => WAITING.chose_reject('New Member', ''),
  'WAITING.tracks(one)': () => WAITING.tracks(1),
  'WAITING.fix_wrong_count(one)': () => WAITING.fix_wrong_count(1, 12),
  'WAITING.dropped(another admin)': () => WAITING.dropped('New Member', 'Root Admin', 'December 18'),
  'WAITING.stop_changed(no library name)': () => WAITING.stop_changed('', 'December 17'),
  'WAITING.stop_held(no names)': () => WAITING.stop_held('', ''),
  'WAITING.stop_other(no name)': () => WAITING.stop_other(''),
  'WAITING.restarted(no name)': () => WAITING.restarted(''),
  'WAITING.drop_question(no name)': () => WAITING.drop_question(''),
  'WAITING.drop_means(no library name)': () => WAITING.drop_means('', 'New Member'),
  'WAITING.dropped_stopped(no name)': () => WAITING.dropped_stopped(''),
  'WAITING.stop_settled(no name)': () => WAITING.stop_settled(''),
  'WAITING.quoted(no name)': () => WAITING.quoted('')
};

/** The representative line of the function `name`, or a failure when no sample walks it. */
function sampled(name: string): string {
  const sample = FUNCTION_SAMPLES[name];
  if (sample === undefined) fail(`deck-coverage: ${name} is an exported function with no FUNCTION_SAMPLES entry to walk it.`);
  return sample();
}

/**
 * Every plain-text export, every dictionary export flattened one
 * level, and every function export's sample, walked from each copy
 * module's own namespace rather than a hand-kept list of its names,
 * so an added string or dictionary is covered without a second edit
 * here. A key names its module when the module is not `deck.ts`.
 */
function deckLeaves(modules: Map<string, Record<string, unknown>>): Leaf[] {
  const leaves: Leaf[] = [];
  const exports = [...modules].flatMap(([file, namespace]) =>
    Object.entries(namespace).map(([name, value]) => [file === 'deck.ts' ? name : `${file}:${name}`, name, value] as const)
  );
  for (const [key, name, value] of exports) {
    if (typeof value === 'string') {
      leaves.push({ key, value });
    } else if (typeof value === 'function') {
      leaves.push({ key: `${key}(sample)`, value: sampled(name) });
    } else if (typeof value === 'object' && value !== null) {
      for (const [field, leaf] of Object.entries(value as Record<string, unknown>)) {
        if (typeof leaf === 'function') {
          leaves.push({ key: `${key}.${field}(sample)`, value: sampled(`${name}.${field}`) });
        } else if (typeof leaf === 'string') {
          leaves.push({ key: `${key}.${field}`, value: leaf });
        } else {
          fail(`deck-coverage: export "${key}.${field}" is not a string or a function; every dictionary export must be flat.`);
        }
      }
    }
  }
  leaves.push({ key: 'unknownAddressLine(null)', value: unknownAddressLine(null) });
  leaves.push({ key: 'pageTitle', value: pageTitle(TITLES.login, 'Example Group') });
  for (const [name, sample] of Object.entries(EXTRA_FUNCTION_SAMPLES)) {
    leaves.push({ key: `${name}(extraSample)`, value: sample() });
  }
  return leaves;
}

/**
 * `pageTitle` with an empty site name returns the state alone, with no
 * dangling ` · ` separator (`title.ts`'s empty-meta case).
 */
function checkPageTitleEmptySiteName(): void {
  const got = pageTitle(TITLES.login, '');
  if (got !== TITLES.login) {
    fail(`deck-coverage: pageTitle(state, '') = ${JSON.stringify(got)}, want ${JSON.stringify(TITLES.login)}`);
  }
}

/** Every auth outcome has a deck line, read from the Go source so a renamed or added constant surfaces here. */
function checkOutcomeCoverage(): void {
  const parsed = parseGoValues(HANDLERS_PATH, GO_OUTCOME_CONST, 'signed_out');
  const missing = parsed.filter((v) => !Object.hasOwn(AUTH_OUTCOMES, v));
  if (missing.length > 0) {
    fail(`deck-coverage: ${missing.length} outcome(s) declared in ${HANDLERS_PATH} with no deck line: ${missing.join(', ')}`);
  }
}

/**
 * Every value `pattern` captures from the Go source at `path`. It fails
 * when the source yields none or lacks `mustHave`, since a pattern that
 * stopped matching would otherwise pass with nothing to check.
 */
function parseGoValues(path: string, pattern: RegExp, mustHave: string): string[] {
  const values = [...readFileSync(path, 'utf8').matchAll(pattern)].map((m) => m[1]);
  if (!values.includes(mustHave)) {
    fail(
      `deck-coverage: ${path} parsed to ${JSON.stringify(values)}, want it to name "${mustHave}"; the constant parser's pattern may be broken.`
    );
  }
  return values;
}

/** Every error detail and wire code the server can answer has a deck line. */
function checkAPICoverage(): void {
  const details = parseGoValues(DETAILS_PATH, GO_DETAIL_CONST, 'last_admin');
  const missingDetails = details.filter((v) => !Object.hasOwn(API_DETAILS, v));
  if (missingDetails.length > 0) {
    fail(`deck-coverage: ${missingDetails.length} error detail(s) in ${DETAILS_PATH} with no API_DETAILS line: ${missingDetails.join(', ')}`);
  }
  const codes = parseGoValues(ERRORS_PATH, GO_CODE_CONST, 'unauthenticated');
  const missingCodes = codes.filter((v) => !Object.hasOwn(API_REFUSALS, v));
  if (missingCodes.length > 0) {
    fail(`deck-coverage: ${missingCodes.length} wire code(s) in ${ERRORS_PATH} with no API_REFUSALS line: ${missingCodes.join(', ')}`);
  }
}

const FORBIDDEN_CHAR = /[<>&'"]/;

function checkForbiddenChars(leaves: Leaf[]): void {
  for (const { key, value } of leaves) {
    const m = value.match(FORBIDDEN_CHAR);
    if (m) {
      fail(`deck-coverage: deck value "${key}" carries a forbidden character (${m[0]}): ${value}`);
    }
  }
}

function checkSignOutWording(): void {
  const lines = [SIGN_OUT_CONTROL, AUTH_OUTCOMES.signed_out];
  for (const line of lines) {
    const low = line.toLowerCase();
    if (low.includes('everywhere') || low.includes('revoked')) {
      fail(`deck-coverage: a sign-out line claims revocation: "${line}"`);
    }
  }
}

const AT_HTML = /\{@html/;

function checkNoAtHtml(files: string[]): void {
  const violations: string[] = [];
  for (const rel of files) {
    const text = stripComments(rel, readFileSync(join(SRC_ROOT, rel), 'utf8'));
    text.split('\n').forEach((line, i) => {
      if (AT_HTML.test(line)) violations.push(`${rel}:${i + 1}`);
    });
  }
  if (violations.length > 0) {
    fail(`deck-coverage: {@html} found; every deck consumer must render by text interpolation: ${violations.join(', ')}`);
  }
}

async function main(): Promise<void> {
  const files = walk(SRC_ROOT);
  if (files.length === 0) {
    fail(`deck-coverage: ${SRC_ROOT} holds no file; an empty iteration is not a pass.`);
  }

  checkOutcomeCoverage();
  checkAPICoverage();
  checkRequiredTitles();

  const modules = await copyModules();
  if (!modules.has('deck.ts')) {
    fail(`deck-coverage: ${COPY_ROOT} holds no deck.ts; the walk would check nothing.`);
  }
  const leaves = deckLeaves(modules);
  if (leaves.length === 0) {
    fail('deck-coverage: the deck exports no string; an empty iteration is not a pass.');
  }
  checkForbiddenChars(leaves);
  checkSignOutWording();
  checkNoAtHtml(files);
  checkPageTitleEmptySiteName();

  process.stdout.write(
    `deck-coverage: passed, ${leaves.length} value(s) from ${modules.size} copy module(s) checked, ${files.length} src file(s) scanned for {@html}.\n`
  );
}

if (isMainModule(import.meta.url)) {
  await main();
}
