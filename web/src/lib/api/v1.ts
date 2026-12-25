/**
 * The cookie mount's `/api/v1` operations (`internal/ops/opshttp/mount.go`,
 * contract `openapi.yaml`), one typed function each. Each answer is
 * decoded at this boundary into camelCase types, element by element, so
 * a page never reads a wire name or an unchecked cast.
 */
import { isRecord, oneOf, post, type Result } from './request.js';

/** One member as `list_members` and `add_member` answer it. */
export interface Member {
  userId: string;
  address: string;
  displayName: string;
  username: string;
  admin: boolean;
}

/** What `add_member` takes. */
export interface NewMember {
  address: string;
  displayName: string;
  username: string;
}

const SETTING_HOMES = ['store', 'environment'] as const;
const SETTING_APPLIES = ['immediately', 'next_operation', 'restart'] as const;
const SETTING_SENSITIVITIES = ['sensitive', 'not_sensitive'] as const;
const SETTING_SOURCES = ['admin', 'env_seed', 'environment', 'default'] as const;
const SETTING_KINDS = ['integer', 'duration', 'number', 'text', 'list', 'bool'] as const;

/** Where a key's value lives: the store the admin edits, or the environment file alone. */
export type SettingHome = (typeof SETTING_HOMES)[number];
/** When a change to a key takes effect. */
export type SettingApply = (typeof SETTING_APPLIES)[number];
/** Whether a key's value is sensitive. */
export type SettingSensitivity = (typeof SETTING_SENSITIVITIES)[number];
/** Where a stored value came from. */
export type SettingSource = (typeof SETTING_SOURCES)[number];
/** How a key's value reads; a `bool` key's value is `true` or `false`. */
export type SettingKind = (typeof SETTING_KINDS)[number];

/**
 * One registered key as `list_settings` answers it. `value` and `source`
 * are absent for a key with no value, and `kind` for a key only the
 * environment sets.
 */
export interface Setting {
  key: string;
  home: SettingHome;
  description: string;
  apply: SettingApply;
  sensitivity: SettingSensitivity;
  kind?: SettingKind;
  value?: string;
  source?: SettingSource;
}

/** What `set_setting` and `reset_setting` answer with. */
export interface SettingWrite {
  key: string;
  apply: SettingApply;
  source: SettingSource;
}

function memberOf(value: unknown): Member | undefined {
  if (!isRecord(value)) return undefined;
  const { user_id: userId, address, display_name: displayName, username, admin } = value;
  if (typeof userId !== 'string' || typeof address !== 'string' || typeof displayName !== 'string') return undefined;
  if (typeof username !== 'string' || typeof admin !== 'boolean') return undefined;
  return { userId, address, displayName, username, admin };
}

function settingOf(value: unknown): Setting | undefined {
  if (!isRecord(value)) return undefined;
  const { key, home, description, apply, sensitivity, kind, value: stored, source } = value;
  if (typeof key !== 'string' || typeof description !== 'string') return undefined;
  if (!oneOf(SETTING_HOMES, home) || !oneOf(SETTING_APPLIES, apply) || !oneOf(SETTING_SENSITIVITIES, sensitivity)) {
    return undefined;
  }
  if (stored !== undefined && typeof stored !== 'string') return undefined;
  if (source !== undefined && !oneOf(SETTING_SOURCES, source)) return undefined;
  if (kind !== undefined && !oneOf(SETTING_KINDS, kind)) return undefined;
  return { key, home, description, apply, sensitivity, kind, value: stored, source };
}

function settingWriteOf(body: Record<string, unknown>): SettingWrite | undefined {
  const { key, apply, source } = body;
  if (typeof key !== 'string' || !oneOf(SETTING_APPLIES, apply) || !oneOf(SETTING_SOURCES, source)) return undefined;
  return { key, apply, source };
}

/** Every element of `list` decoded, or `undefined` when `list` is not an array or any element fails. */
function listOf<T>(list: unknown, decode: (value: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(list)) return undefined;
  const out: T[] = [];
  for (const element of list) {
    const decoded = decode(element);
    if (decoded === undefined) return undefined;
    out.push(decoded);
  }
  return out;
}

// The `/api/v1` operations this client calls, so a misspelled path fails the type check.
type Operation =
  | 'list_members'
  | 'add_member'
  | 'remove_member'
  | 'demote_member'
  | 'list_settings'
  | 'set_setting'
  | 'reset_setting';

function call<T>(
  operation: Operation,
  request: object,
  decode: (body: Record<string, unknown>) => T | undefined
): Promise<Result<T>> {
  return post(`api/v1/${operation}`, request, (body, ok) => (ok ? decode(body) : undefined));
}

// Remove and demote answer an empty object, so success carries no value.
const empty = (): null => null;

export function listMembers(): Promise<Result<Member[]>> {
  return call('list_members', {}, (body) => listOf(body.members, memberOf));
}

export function addMember(member: NewMember): Promise<Result<Member>> {
  const request = { address: member.address, display_name: member.displayName, username: member.username };
  return call('add_member', request, (body) => memberOf(body.member));
}

export function removeMember(userId: string): Promise<Result<null>> {
  return call('remove_member', { user_id: userId }, empty);
}

export function demoteMember(userId: string): Promise<Result<null>> {
  return call('demote_member', { user_id: userId }, empty);
}

/** A numeric key's stored value as a number, or null for no value or one that is not whole digits. */
export function numericSetting(value: string | undefined): number | null {
  return value !== undefined && /^\d+$/.test(value) ? Number(value) : null;
}

export function listSettings(): Promise<Result<Setting[]>> {
  return call('list_settings', {}, (body) => listOf(body.settings, settingOf));
}

export function setSetting(key: string, value: string): Promise<Result<SettingWrite>> {
  return call('set_setting', { key, value }, settingWriteOf);
}

export function resetSetting(key: string): Promise<Result<SettingWrite>> {
  return call('reset_setting', { key }, settingWriteOf);
}
