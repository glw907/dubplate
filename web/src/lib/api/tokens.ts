/**
 * The picture sources' token state, as `list_source_tokens` answers it
 * (`internal/ops/opshttp/openapi.yaml`). No answer carries a token, so
 * this client reads only whether each source has one saved.
 */
import { isRecord, post, type Result } from './request.js';

/** Whether one source that takes a token has one saved. */
export interface SourceToken {
  source: string;
  set: boolean;
}

/**
 * What `list_source_tokens` answers. `fresh` says whether the caller's
 * sign-in passes the re-authentication gate now; `tokens` names every
 * source the server knows that takes a token, so a source absent from it
 * is one this server can't use.
 */
export interface SourceTokens {
  fresh: boolean;
  tokens: SourceToken[];
}

function sourceTokenOf(value: unknown): SourceToken | undefined {
  if (!isRecord(value)) return undefined;
  const { source, set } = value;
  if (typeof source !== 'string' || typeof set !== 'boolean') return undefined;
  return { source, set };
}

function sourceTokensOf(body: Record<string, unknown>): SourceTokens | undefined {
  const { fresh, tokens } = body;
  if (typeof fresh !== 'boolean' || !Array.isArray(tokens)) return undefined;
  const decoded: SourceToken[] = [];
  for (const element of tokens) {
    const token = sourceTokenOf(element);
    if (token === undefined) return undefined;
    decoded.push(token);
  }
  return { fresh, tokens: decoded };
}

export function listSourceTokens(): Promise<Result<SourceTokens>> {
  return post('api/v1/list_source_tokens', {}, (body, ok) => (ok ? sourceTokensOf(body) : undefined));
}
