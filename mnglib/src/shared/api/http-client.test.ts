import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe("browser refresh", () => {
  it("uses one refresh for concurrent requests rejected with the same access token", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    let finishRefresh: (response: Response) => void = () => {
      throw new Error("refresh not started");
    };
    const refreshPending = new Promise<Response>((resolve) => {
      finishRefresh = resolve;
    });
    const fetchMock = vi.fn((input: string, init?: RequestInit) => {
      if (input.endsWith("/auth/browser/refresh")) return refreshPending;
      if (new Headers(init?.headers).get("Authorization") === "Bearer old-access") {
        return Promise.resolve(new Response("{}", { status: 401 }));
      }
      return Promise.resolve(new Response(JSON.stringify({ data: "ok" }), { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const { http } = await import("./http-client");
    const { tokenStorage } = await import("./token-storage");
    tokenStorage.set("old-access");

    const first = http.get<{ data: string }>("/me/profile");
    const second = http.get<{ data: string }>("/me/settings");
    await vi.waitFor(() => {
      expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/browser/refresh"))).toHaveLength(1);
    });
    finishRefresh(new Response(JSON.stringify({ accessToken: "new-access" }), { status: 200 }));

    await expect(Promise.all([first, second])).resolves.toEqual([{ data: "ok" }, { data: "ok" }]);
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/browser/refresh"))).toHaveLength(1);
  });

  it("retries a late 401 with the already refreshed token instead of rotating again", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    let rejectLateRequest: (response: Response) => void = () => {
      throw new Error("request not started");
    };
    const lateRequest = new Promise<Response>((resolve) => {
      rejectLateRequest = resolve;
    });
    const fetchMock = vi.fn((input: string, init?: RequestInit) => {
      if (input.endsWith("/auth/browser/refresh")) {
        return Promise.resolve(new Response(JSON.stringify({ accessToken: "new-access" }), { status: 200 }));
      }
      if (new Headers(init?.headers).get("Authorization") === "Bearer old-access") {
        return input.endsWith("/me/settings") ? lateRequest : Promise.resolve(new Response("{}", { status: 401 }));
      }
      return Promise.resolve(new Response(JSON.stringify({ data: "ok" }), { status: 200 }));
    });
    vi.stubGlobal("fetch", fetchMock);
    const { http } = await import("./http-client");
    const { tokenStorage } = await import("./token-storage");
    tokenStorage.set("old-access");

    const late = http.get<{ data: string }>("/me/settings");
    await expect(http.get<{ data: string }>("/me/profile")).resolves.toEqual({ data: "ok" });
    rejectLateRequest(new Response("{}", { status: 401 }));
    await expect(late).resolves.toEqual({ data: "ok" });
    expect(fetchMock.mock.calls.filter(([url]) => url.endsWith("/auth/browser/refresh"))).toHaveLength(1);
  });

  it("rotates via an HttpOnly cookie, without reading a refresh token from JS", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    document.cookie = "mnglib_refresh=stale-js-cookie; path=/";
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response("{}", { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ accessToken: "new-access" }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ data: "ok" }), { status: 200 }));
    vi.stubGlobal("fetch", fetchMock);
    const { http } = await import("./http-client");
    const { tokenStorage } = await import("./token-storage");
    tokenStorage.set("old-access");

    await expect(http.get<{ data: string }>("/me/profile")).resolves.toEqual({ data: "ok" });
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(fetchMock.mock.calls[1]?.[0]).toBe("https://api.example.test/auth/browser/refresh");
    expect(fetchMock.mock.calls[1]?.[1]).toMatchObject({
      method: "POST",
      credentials: "include",
    });
    expect(fetchMock.mock.calls[1]?.[1]?.body).toBeUndefined();
    expect(tokenStorage.get()).toBe("new-access");
  });

  it("never loops when a refreshed access token is still rejected", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    const fetchMock = vi.fn()
      .mockResolvedValueOnce(new Response("{}", { status: 401 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ accessToken: "new-access" }), { status: 200 }))
      .mockResolvedValueOnce(new Response("{}", { status: 401 }));
    vi.stubGlobal("fetch", fetchMock);
    const { http } = await import("./http-client");
    const { tokenStorage } = await import("./token-storage");
    tokenStorage.set("old-access");

    await expect(http.get("/me/profile")).rejects.toThrow();
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(tokenStorage.get()).toBeNull();
  });
});

describe("refresh during an outage or a rate limit", () => {
  it.each([503, 429])("keeps the access token and reports a %i", async (status) => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    vi.stubGlobal("window", {});
    vi.stubGlobal("fetch", vi.fn((input: string) =>
      Promise.resolve(new Response("{}", { status: input.endsWith("/auth/browser/refresh") ? status : 401 }))
    ));
    const { http } = await import("./http-client");
    const { tokenStorage } = await import("./token-storage");
    tokenStorage.set("old-access");

    await expect(http.get("/me/profile")).rejects.toMatchObject({ status });
    expect(tokenStorage.get()).toBe("old-access");
  });
});

describe("refresh across tabs", () => {
  it("never has two tabs rotating the session cookie at the same time", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.stubGlobal("window", {});
    let queue: Promise<unknown> = Promise.resolve();
    const locks = {
      request: (_name: string, task: () => Promise<unknown>) => {
        const run = queue.then(task);
        queue = run.catch(() => undefined);
        return run;
      },
    };
    vi.stubGlobal("navigator", { locks });
    let inFlight = 0;
    let mostAtOnce = 0;
    let rotations = 0;
    vi.stubGlobal("fetch", vi.fn(async (input: string, init?: RequestInit) => {
      if (input.endsWith("/auth/browser/refresh")) {
        mostAtOnce = Math.max(mostAtOnce, ++inFlight);
        await new Promise((resolve) => setTimeout(resolve, 10));
        inFlight--;
        return new Response(JSON.stringify({ accessToken: `access-${++rotations}` }), { status: 200 });
      }
      const authorized = new Headers(init?.headers).has("Authorization");
      return new Response("{}", { status: authorized ? 200 : 401 });
    }));
    const openTab = async () => {
      vi.resetModules();
      return (await import("./http-client")).http;
    };
    const first = await openTab();
    const second = await openTab();

    await Promise.all([first.get("/me/profile"), second.get("/me/profile")]);

    expect(rotations).toBe(2);
    expect(mostAtOnce).toBe(1);
  });
});
