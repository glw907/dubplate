/**
 * The web app's one client: every call to the server is a POST through
 * {@link post}, read into one {@link Result}. Every URL composes from the
 * runtime base, never a root-absolute literal, so a deployment under any
 * prefix reaches its own server.
 */
import { resolve } from '$app/paths';

const LOGIN_PAGE = 'login';

// The endpoints sit at the base's root beside the pages, and `resolve`
// accepts only a page's own path, so the base root is read off the
// login page's resolved path. That holds under path routing only: hash
// routing resolves a page to a `#/` URL with no base root to read, so a
// `#` answer, or any answer not ending in the login page's path, throws
// at load rather than compose a wrong endpoint.
const loginPath = resolve(LOGIN_PAGE);
if (loginPath.startsWith('#') || !loginPath.endsWith(`/${LOGIN_PAGE}`)) {
  throw new Error(`resolve('${LOGIN_PAGE}') answered ${JSON.stringify(loginPath)}, not a path ending in /${LOGIN_PAGE}`);
}
const baseRoot = loginPath.slice(0, -LOGIN_PAGE.length);

/**
 * The URL of `path` under the runtime base: the one composition of the
 * base root, so a deployment under any prefix reaches its own server.
 * `path` has no leading slash, and an empty `path` answers the base root.
 */
export function serverURL(path: string): string {
  return baseRoot + path;
}

const DECISIONS = ['release', 'unlisted', 'back', 'reject'] as const;
const ENDINGS = ['cancelled', 'gone'] as const;

/**
 * What a refusal says past its code and detail, each absent when the
 * server sent none or one of another shape.
 */
interface RefusalFacts {
  /** The audio tracks a named release and the upload hold, when the two differ. */
  tracks?: { release: number; upload: number };
  /** The admin's decision that already closed the ask. */
  decided?: { by: string; outcome: (typeof DECISIONS)[number] };
  /** How the ask ended with no admin's decision; `who` cancelled it, and is empty for an upload that is gone. */
  closed?: { outcome: (typeof ENDINGS)[number]; who: string };
}

interface Refusal extends RefusalFacts {
  code: string;
  detail: string;
  error: Record<string, unknown>;
}

/**
 * One call's result. `ok` carries the endpoint's answer, decoded.
 * `refused` is a JSON error body (`{ error: { code, detail? } }`), so
 * `code` and `detail` are the server's, `error` is the whole error
 * object, for the fields an operation adds (`rejects`), and
 * {@link RefusalFacts} are the ones decoded here. `cross_origin`
 * is the origin check's 403 (`internal/serve/origin.go`), `network_failure` a request
 * that never reached the server, and `failed` every other answer: one
 * that is not JSON, or not the shape its endpoint promises.
 */
export type Result<T> =
  | { kind: 'ok'; value: T }
  | ({ kind: 'refused'; status: number } & Refusal)
  | { kind: 'cross_origin' }
  | { kind: 'network_failure' }
  | { kind: 'failed' };

/** Every {@link Result} that is not `ok`. */
export type Failure = Exclude<Result<unknown>, { kind: 'ok' }>;

/**
 * Reads an endpoint's JSON object answer into its value, or `undefined`
 * when the answer is not the endpoint's shape. `ok` is the HTTP status's
 * success bit: the auth endpoints answer an outcome at every status, the
 * `/api/v1` operations only at a success.
 */
export type Decoder<T> = (body: Record<string, unknown>, ok: boolean) => T | undefined;

/** Whether `value` is a JSON object: not null, not an array. */
export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/** Whether `value` is one of the strings in the closed list `set`. */
export function oneOf<T extends string>(set: readonly T[], value: unknown): value is T {
  return typeof value === 'string' && (set as readonly string[]).includes(value);
}

/** Whether `value` has the shape of the server's ids, which is the only shape to send it. */
export function isId(value: unknown): value is string {
  return typeof value === 'string' && /^[0-9a-f]{32}$/.test(value);
}

/** Whether `value` is a cover's content hash. */
export function isCoverHash(value: unknown): value is string {
  return typeof value === 'string' && /^[0-9a-f]{64}$/.test(value);
}

/** `value` read as a wire date-time, or `undefined` when it is not one. */
export function dateOf(value: unknown): Date | undefined {
  if (typeof value !== 'string') return undefined;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

/** `value` as a list of what `decode` reads, or `undefined` when it is no list or one element is out of shape. */
export function listOf<T>(value: unknown, decode: (element: Record<string, unknown>) => T | undefined): T[] | undefined {
  if (!Array.isArray(value)) return undefined;
  const list: T[] = [];
  for (const element of value) {
    const decoded = isRecord(element) ? decode(element) : undefined;
    if (decoded === undefined) return undefined;
    list.push(decoded);
  }
  return list;
}

/** Whether `value` is a whole number from 0 up. */
export function isCount(value: unknown): value is number {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0;
}

function factsOf(error: Record<string, unknown>): RefusalFacts {
  const facts: RefusalFacts = {};
  const { tracks, decided, closed } = error;
  if (isRecord(tracks) && isCount(tracks.release) && isCount(tracks.upload)) {
    facts.tracks = { release: tracks.release, upload: tracks.upload };
  }
  if (isRecord(decided) && typeof decided.by === 'string' && oneOf(DECISIONS, decided.outcome)) {
    facts.decided = { by: decided.by, outcome: decided.outcome };
  }
  if (isRecord(closed) && oneOf(ENDINGS, closed.outcome)) {
    facts.closed = { outcome: closed.outcome, who: typeof closed.who === 'string' ? closed.who : '' };
  }
  return facts;
}

function refusalOf(body: Record<string, unknown> | null): Refusal | null {
  const error = body?.error;
  if (!isRecord(error) || typeof error.code !== 'string') return null;
  return { code: error.code, detail: typeof error.detail === 'string' ? error.detail : '', error, ...factsOf(error) };
}

async function jsonObject(response: Response): Promise<Record<string, unknown> | null> {
  try {
    const body: unknown = await response.json();
    return isRecord(body) ? body : null;
  } catch {
    return null;
  }
}

/**
 * POSTs `body` to the endpoint `name` under the runtime base: form-encoded
 * when it is a `URLSearchParams`, as JSON otherwise.
 * @remarks
 * A 403 reads as `cross_origin` unless its body is a JSON refusal. The
 * origin check answers 403 in plain text, while an `/api/v1` operation's
 * own 403 (`forbidden`, `reauthentication_required`) carries an error body.
 * A `signal` aborts the call, which reads as `network_failure`.
 */
export async function post<T>(
  name: string,
  body: URLSearchParams | object,
  decode: Decoder<T>,
  signal?: AbortSignal
): Promise<Result<T>> {
  const form = body instanceof URLSearchParams;
  let response: Response;
  try {
    response = await fetch(serverURL(name), {
      method: 'POST',
      body: form ? body : JSON.stringify(body),
      headers: { 'Content-Type': form ? 'application/x-www-form-urlencoded' : 'application/json' },
      signal
    });
  } catch {
    return { kind: 'network_failure' };
  }
  const answer = await jsonObject(response);
  const refusal = response.ok ? null : refusalOf(answer);
  if (refusal) return { kind: 'refused', status: response.status, ...refusal };
  if (response.status === 403) return { kind: 'cross_origin' };
  if (answer === null) return { kind: 'failed' };
  const value = decode(answer, response.ok);
  return value === undefined ? { kind: 'failed' } : { kind: 'ok', value };
}
