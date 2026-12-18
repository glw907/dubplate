/**
 * The app password operations (`internal/ops/apppass.go`, contract
 * `internal/ops/opshttp/openapi.yaml`): a member's own credentials for a
 * music app. Only {@link createAppPassword}'s answer carries a password;
 * no later call returns it.
 */
import { isRecord, post, type Result } from './request.js';

/**
 * One of the caller's live app passwords. `lastUsedAt` is null until a
 * music app first signs in with it, and `readable` is false for one
 * sealed under a key the server no longer holds, as after a restore.
 */
export interface AppPassword {
  appPasswordId: string;
  name: string;
  createdAt: Date;
  lastUsedAt: Date | null;
  readable: boolean;
}

/** The caller's live app passwords and the most they may hold at once. */
export interface AppPasswordList {
  appPasswords: AppPassword[];
  cap: number;
}

/** A new app password, its password, and the username a music app signs in with. */
export interface MadeAppPassword {
  appPassword: AppPassword;
  password: string;
  username: string;
}

/** `value` read as a wire date-time, or `undefined` when it is not one. */
function dateOf(value: unknown): Date | undefined {
  if (typeof value !== 'string') return undefined;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? undefined : date;
}

function appPasswordOf(value: unknown): AppPassword | undefined {
  if (!isRecord(value)) return undefined;
  const { app_password_id: appPasswordId, name, created_at: created, last_used_at: lastUsed, readable } = value;
  if (typeof appPasswordId !== 'string' || appPasswordId === '' || typeof name !== 'string' || typeof readable !== 'boolean') return undefined;
  const createdAt = dateOf(created);
  const lastUsedAt = lastUsed === null ? null : dateOf(lastUsed);
  if (createdAt === undefined || lastUsedAt === undefined) return undefined;
  return { appPasswordId, name, createdAt, lastUsedAt, readable };
}

function listOf(body: Record<string, unknown>): AppPasswordList | undefined {
  const { app_passwords: list, cap } = body;
  if (!Array.isArray(list) || typeof cap !== 'number' || !Number.isInteger(cap) || cap < 0) return undefined;
  const appPasswords: AppPassword[] = [];
  for (const element of list) {
    const decoded = appPasswordOf(element);
    if (decoded === undefined) return undefined;
    appPasswords.push(decoded);
  }
  return { appPasswords, cap };
}

function madeOf(body: Record<string, unknown>): MadeAppPassword | undefined {
  const { app_password: made, password, username } = body;
  const appPassword = appPasswordOf(made);
  if (appPassword === undefined || typeof password !== 'string' || typeof username !== 'string') return undefined;
  return { appPassword, password, username };
}

export function listMyAppPasswords(): Promise<Result<AppPasswordList>> {
  return post('api/v1/list_my_app_passwords', {}, (body, ok) => (ok ? listOf(body) : undefined));
}

export function createAppPassword(name: string): Promise<Result<MadeAppPassword>> {
  return post('api/v1/create_app_password', { name }, (body, ok) => (ok ? madeOf(body) : undefined));
}

// A removal answers an empty object, so success carries no value.
export function removeMyAppPassword(appPasswordId: string): Promise<Result<null>> {
  return post('api/v1/remove_my_app_password', { app_password_id: appPasswordId }, (_body, ok) => (ok ? null : undefined));
}
