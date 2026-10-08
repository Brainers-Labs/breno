/** An error response from the Breno API ({success:false, error:{code,message,details}}). */
export class BrenoError extends Error {
  readonly status: number;
  readonly code: string;
  readonly details?: unknown;
  /** Seconds to wait before retrying (429 responses). */
  readonly retryAfter?: number;

  constructor(status: number, code: string, message: string, details?: unknown, retryAfter?: number) {
    super(message || code);
    this.name = new.target.name;
    this.status = status;
    this.code = code;
    this.details = details;
    this.retryAfter = retryAfter;
  }
}

/** 401: missing, invalid, expired or revoked token. */
export class AuthenticationError extends BrenoError {}
/** 403: the token lacks the scope (code INSUFFICIENT_SCOPE), the route needs a signed-in session (SESSION_REQUIRED), or the role forbids it. */
export class PermissionError extends BrenoError {}
/** 404: no such item, or one the token's owner may not read. */
export class NotFoundError extends BrenoError {}
/** 400 / 422: invalid request. */
export class ValidationError extends BrenoError {}
/** 429: rate limited; see retryAfter. */
export class RateLimitError extends BrenoError {}

export function errorFor(status: number, code: string, message: string, details?: unknown, retryAfter?: number): BrenoError {
  const C =
    status === 401
      ? AuthenticationError
      : status === 403
        ? PermissionError
        : status === 404
          ? NotFoundError
          : status === 429
            ? RateLimitError
            : status === 400 || status === 422
              ? ValidationError
              : BrenoError;
  return new C(status, code, message, details, retryAfter);
}
