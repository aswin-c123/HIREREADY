"use client";

/** Browser client for the Go API, reached same-origin through /api/v1. */

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
  ) {
    super(message);
  }
}

let cached: { token: string; exp: number } | null = null;
let pending: Promise<string> | null = null;

async function fetchToken(): Promise<string> {
  const res = await fetch("/api/token", { cache: "no-store" });
  if (res.status === 401) {
    cached = null;
    // a full navigation on purpose: the session is gone, so drop all client state
    // eslint-disable-next-line @next/next/no-location-assign-relative-destination
    window.location.assign(`/signin?next=${encodeURIComponent(location.pathname + location.search)}`);
    throw new ApiError(401, "unauthenticated", "Sign in to continue");
  }
  if (!res.ok) throw new ApiError(res.status, "token", "Could not reach the server");
  const j = (await res.json()) as { token: string; expires_at: number };
  cached = { token: j.token, exp: j.expires_at * 1000 };
  return j.token;
}

export async function token(force = false): Promise<string> {
  if (!force && cached && cached.exp - Date.now() > 30_000) return cached.token;
  pending ??= fetchToken().finally(() => {
    pending = null;
  });
  return pending;
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const send = async (t: string) =>
    fetch(`/api/v1${path}`, {
      ...init,
      headers: {
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...init.headers,
        Authorization: `Bearer ${t}`,
      },
      cache: "no-store",
    });
  let res = await send(await token());
  if (res.status === 401) res = await send(await token(true));
  if (!res.ok) {
    let code = "error";
    let message = "Something went wrong. Try again.";
    try {
      const j = (await res.json()) as { error?: { code: string; message: string } };
      if (j.error) ({ code, message } = j.error);
    } catch {
      /* not JSON: keep the generic message */
    }
    throw new ApiError(res.status, code, message);
  }
  if (res.status === 204) return undefined as T; // saves answer with no body
  return (await res.json()) as T;
}

/** A raw authorised fetch for streaming and file uploads. The caller reads the response itself. */
export async function authFetch(path: string, init: RequestInit = {}): Promise<Response> {
  const send = async (t: string) =>
    fetch(`/api/v1${path}`, { ...init, headers: { ...init.headers, Authorization: `Bearer ${t}` }, cache: "no-store" });
  let res = await send(await token());
  if (res.status === 401) res = await send(await token(true));
  return res;
}

export async function errorOf(res: Response): Promise<ApiError> {
  let code = "error";
  let message = "Something went wrong. Try again.";
  try {
    const j = (await res.json()) as { error?: { code: string; message: string } };
    if (j.error) ({ code, message } = j.error);
  } catch {
    /* not JSON */
  }
  return new ApiError(res.status, code, message);
}
