/**
 * The admin's playback operations (`internal/ops/apppass.go` and
 * `internal/ops/volume.go`, contract `internal/ops/opshttp/openapi.yaml`):
 * every member's app passwords, removing one, a member's cap, and the
 * served volume. Each answers `forbidden` to a caller who is not an
 * admin, and no answer carries a password, a track, or a time of day.
 */
import { isRecord, post, type Result } from './request.js';

/**
 * One member's live app password, as the admin's list carries it.
 * `addresses` is null when the server does not count client addresses.
 */
export interface MemberAppPassword {
  appPasswordId: string;
  name: string;
  userId: string;
  displayName: string;
  createdAt: Date;
  lastUsedAt: Date | null;
  addresses: number | null;
}

/** Every member's live app passwords, and whether the server counts addresses. */
export interface MemberAppPasswordList {
  appPasswords: MemberAppPassword[];
  addressesCounted: boolean;
}

/**
 * One app password's or share's last 24 hours. `appPasswordName` is
 * empty and `shareId` set for a share. `bytes` is rounded up to a
 * multiple of 10 MB and `tracks` to a multiple of 25.
 */
export interface VolumeRow {
  userId: string;
  displayName: string;
  appPasswordId: string | null;
  appPasswordName: string;
  shareId: string | null;
  bytes: number;
  tracks: number;
}

/** The last 24 hours' rows and the week's streams, one total for everyone. */
export interface ServedVolume {
  rows: VolumeRow[];
  weekStreams: number;
}

function dateOf(value: unknown): Date | undefined {
  if (typeof value !== 'string') return undefined;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

function countOf(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isInteger(value) && value >= 0 ? value : undefined;
}

function idOf(value: unknown): string | null | undefined {
  if (value === null) return null;
  return typeof value === 'string' && value !== '' ? value : undefined;
}

function memberAppPasswordOf(value: unknown): MemberAppPassword | undefined {
  if (!isRecord(value)) return undefined;
  const { app_password_id: appPasswordId, name, user_id: userId, display_name: displayName } = value;
  if (typeof appPasswordId !== 'string' || appPasswordId === '' || typeof name !== 'string') return undefined;
  if (typeof userId !== 'string' || userId === '' || typeof displayName !== 'string') return undefined;
  const createdAt = dateOf(value.created_at);
  const lastUsedAt = value.last_used_at === null ? null : dateOf(value.last_used_at);
  const addresses = value.addresses === null ? null : countOf(value.addresses);
  if (createdAt === undefined || lastUsedAt === undefined || addresses === undefined) return undefined;
  return { appPasswordId, name, userId, displayName, createdAt, lastUsedAt, addresses };
}

/** `list` decoded element by element, or `undefined` when it is no array or any element fails. */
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

function memberListOf(body: Record<string, unknown>): MemberAppPasswordList | undefined {
  const appPasswords = listOf(body.app_passwords, memberAppPasswordOf);
  const addressesCounted = body.addresses_counted;
  if (appPasswords === undefined || typeof addressesCounted !== 'boolean') return undefined;
  return { appPasswords, addressesCounted };
}

function volumeRowOf(value: unknown): VolumeRow | undefined {
  if (!isRecord(value)) return undefined;
  const { user_id: userId, display_name: displayName, app_password_name: appPasswordName } = value;
  if (typeof userId !== 'string' || userId === '' || typeof displayName !== 'string') return undefined;
  if (typeof appPasswordName !== 'string') return undefined;
  const appPasswordId = idOf(value.app_password_id);
  const shareId = idOf(value.share_id);
  const bytes = countOf(value.bytes);
  const tracks = countOf(value.tracks);
  if (appPasswordId === undefined || shareId === undefined || bytes === undefined || tracks === undefined) return undefined;
  // Exactly one of the two sent the bytes.
  if ((appPasswordId === null) === (shareId === null)) return undefined;
  return { userId, displayName, appPasswordId, appPasswordName, shareId, bytes, tracks };
}

function volumeOf(body: Record<string, unknown>): ServedVolume | undefined {
  const rows = listOf(body.rows, volumeRowOf);
  const weekStreams = countOf(body.week_streams);
  if (rows === undefined || weekStreams === undefined) return undefined;
  return { rows, weekStreams };
}

export function listAppPasswords(): Promise<Result<MemberAppPasswordList>> {
  return post('api/v1/list_app_passwords', {}, (body, ok) => (ok ? memberListOf(body) : undefined));
}

// A removal answers an empty object, so success carries no value.
export function removeAppPassword(appPasswordId: string): Promise<Result<null>> {
  return post('api/v1/remove_app_password', { app_password_id: appPasswordId }, (_body, ok) => (ok ? null : undefined));
}

/** Sets the member's own cap, or clears it with `null` so the library's applies. */
export function setAppPasswordCap(userId: string, cap: number | null): Promise<Result<null>> {
  return post('api/v1/set_app_password_cap', { user_id: userId, cap }, (_body, ok) => (ok ? null : undefined));
}

export function servedVolume(): Promise<Result<ServedVolume>> {
  return post('api/v1/served_volume', {}, (body, ok) => (ok ? volumeOf(body) : undefined));
}
