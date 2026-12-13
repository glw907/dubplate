/**
 * The two token writes a setup page makes (`internal/ops/opshttp/openapi.yaml`).
 * Each needs a recent sign-in and answers only the source and whether a
 * token is now saved, never the token itself.
 */
import { post, type Result } from './request.js';
import type { SourceToken } from './tokens.js';

function sourceTokenOf(body: Record<string, unknown>, ok: boolean): SourceToken | undefined {
  if (!ok) return undefined;
  const { source, set } = body;
  if (typeof source !== 'string' || typeof set !== 'boolean') return undefined;
  return { source, set };
}

/**
 * Asks the server to check `values` with `source`'s service and save them
 * on its yes.
 * @remarks
 * A shape the server refuses and a service's no both answer
 * `invalid_request` with no detail, so a caller that has already checked
 * the shape reads that code as the service's refusal.
 */
export function setSourceToken(source: string, values: Record<string, string>): Promise<Result<SourceToken>> {
  return post('api/v1/set_source_token', { source, values }, sourceTokenOf);
}

/** Removes `source`'s saved token; clearing a source with none saved succeeds. */
export function clearSourceToken(source: string): Promise<Result<SourceToken>> {
  return post('api/v1/clear_source_token', { source }, sourceTokenOf);
}
