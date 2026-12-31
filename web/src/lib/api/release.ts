import type { Release } from '../release.js';
import { isCount, isRecord } from './request.js';

const isText = (value: unknown): value is string => typeof value === 'string';

/** Decodes a release (`Release` in `internal/ops/submissions.go`), whose parts the server leaves out when it has none. */
export function releaseOf(value: unknown): Release | undefined {
  if (!isRecord(value)) return undefined;
  const { title = '', year = 0, country = '', label = '' } = value;
  if (!isText(title) || !isCount(year) || !isText(country) || !isText(label)) return undefined;
  return { title, year, country, label };
}
