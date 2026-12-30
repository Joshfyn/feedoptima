export interface Health {
  status: "ok" | "degraded";
  version: string;
  commit: string;
  database: { state: "ok" | "error"; path: string; engine?: string; problem?: string };
}

export interface Schema {
  version: number;
  tables: { name: string; rows: number }[];
  money_columns: { table: string; column: string; type: string; ok: boolean }[];
  money_ok: boolean;
  foreign_keys: boolean;
  event_log_protected: boolean;
}

export interface Attempt {
  name: string;
  blocked: boolean;
}

/** Thrown when the service gives no usable answer at all. */
export class Unreachable extends Error {}

/** An error the service explained. The message is safe to show. */
export class ApiError extends Error {
  constructor(readonly code: string, message: string, readonly field?: string) {
    super(message);
  }
}

export const get = <T>(path: string) => request<T>("GET", path);
export const post = <T>(path: string) => request<T>("POST", path);

async function request<T>(method: string, path: string): Promise<T> {
  let response: Response;
  let body: unknown;
  try {
    response = await fetch(path, { method, signal: AbortSignal.timeout(8000) });
    body = await response.json();
  } catch {
    throw new Unreachable();
  }
  if (!response.ok) {
    const e = body as { code: string; message: string; field?: string };
    throw new ApiError(e.code, e.message, e.field);
  }
  return body as T;
}
