import { tokenStorage } from "./token-storage";

const API_BASE_URL = process.env.NEXT_PUBLIC_API_URL ?? "";
let pendingRefresh: Promise<string | null> | null = null;

async function requestNewAccessToken(): Promise<string | null> {
  const response = await fetch(`${API_BASE_URL}/auth/browser/refresh`, {
    method: "POST",
    credentials: "include",
  });
  // An outage or a rate limit says nothing about the session: keep it and report the failure.
  if (response.status >= 500 || response.status === 429) {
    throw new ApiError(response.status, "Session refresh unavailable");
  }
  if (!response.ok) return null;
  const data: unknown = await response.json();
  if (
    typeof data !== "object" || data === null ||
    !("accessToken" in data) || typeof data.accessToken !== "string" ||
    data.accessToken === ""
  ) return null;
  tokenStorage.set(data.accessToken);
  return data.accessToken;
}

function refreshAccessToken(): Promise<string | null> {
  if (!pendingRefresh) {
    // Tabs share the refresh cookie, and replaying a rotated one ends the session.
    // Taking turns means each tab sends the cookie the previous one received.
    const locks = typeof navigator === "undefined" ? undefined : navigator.locks;
    pendingRefresh = (
      locks ? locks.request("mnglib-refresh", requestNewAccessToken) : requestNewAccessToken()
    ).finally(() => {
      pendingRefresh = null;
    });
  }
  return pendingRefresh;
}

export function isMockMode(): boolean {
  return API_BASE_URL === "";
}

/** Absolute address of an API path, for code that cannot go through `http`. */
export function apiUrl(path: string): string {
  return new URL(`${API_BASE_URL}${path}`, window.location.origin).href;
}

export class ApiError extends Error {
  readonly status: number;
  readonly payload: unknown;

  constructor(status: number, message: string, payload?: unknown) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.payload = payload;
  }
}

type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

type RequestOptions = {
  query?: Record<string, string | number | boolean | null | undefined>;
  body?: unknown;
  signal?: AbortSignal;
};

function buildUrl(path: string, query?: RequestOptions["query"]): string {
  const url = `${API_BASE_URL}${path}`;
  if (!query) {
    return url;
  }

  const searchParams = new URLSearchParams();
  for (const [key, value] of Object.entries(query)) {
    if (value !== undefined && value !== null) {
      searchParams.set(key, String(value));
    }
  }

  const queryString = searchParams.toString();
  return queryString ? `${url}?${queryString}` : url;
}

async function request<TResponse>(
  method: HttpMethod,
  path: string,
  options: RequestOptions = {},
  retried = false
): Promise<TResponse> {
  const headers = new Headers({ Accept: "application/json" });
  const token = tokenStorage.get();

  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (options.body !== undefined) {
    headers.set("Content-Type", "application/json");
  }

  const response = await fetch(buildUrl(path, options.query), {
    method,
    headers,
    credentials: "include",
    signal: options.signal,
    body: options.body === undefined ? undefined : JSON.stringify(options.body),
  });

  if (!response.ok) {
    let payload: unknown;

    try {
      payload = await response.json();
    } catch {
      payload = undefined;
    }

    if (response.status === 401 && typeof window !== "undefined" && !path.startsWith("/auth/")) {
      if (!retried) {
        try {
          // A later 401 may arrive after another request already rotated the cookie.
          const currentToken = tokenStorage.get();
          if (token && currentToken !== token) {
            if (currentToken) return request<TResponse>(method, path, options, true);
          } else if (await refreshAccessToken()) {
            return request<TResponse>(method, path, options, true);
          }
        } catch (error) {
          if (error instanceof ApiError) throw error;
          // Any other failed refresh leaves the original 401 as the visible request error.
        }
      }

      tokenStorage.clear();
    }
    throw new ApiError(
      response.status,
      `Request to ${path} failed with status ${response.status}`,
      payload
    );
  }

  if (response.status === 204) {
    return undefined as TResponse;
  }

  return (await response.json()) as TResponse;
}

export const http = {
  get: <TResponse>(path: string, options?: RequestOptions) =>
    request<TResponse>("GET", path, options),
  post: <TResponse>(path: string, options?: RequestOptions) =>
    request<TResponse>("POST", path, options),
  put: <TResponse>(path: string, options?: RequestOptions) =>
    request<TResponse>("PUT", path, options),
  patch: <TResponse>(path: string, options?: RequestOptions) =>
    request<TResponse>("PATCH", path, options),
  delete: <TResponse>(path: string, options?: RequestOptions) =>
    request<TResponse>("DELETE", path, options),
};
