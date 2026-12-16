import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.resetModules();
});

describe("browser auth API", () => {
  it("logs in with the browser route without writing a refresh cookie in JavaScript", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ accessToken: "access-only", user: { id: "user-1" } }), { status: 200 })
    );
    vi.stubGlobal("fetch", fetchMock);
    const { authApi } = await import("./auth-api");
    const { tokenStorage } = await import("@shared/api/token-storage");
    const before = document.cookie;

    await authApi.login("member@example.test", "password");
    expect(fetchMock.mock.calls[0]?.[0]).toBe("https://api.example.test/auth/browser/login");
    expect(document.cookie).toBe(before);
    expect(tokenStorage.get()).toBe("access-only");
  });

  it("revokes the browser session on the server before clearing the access token", async () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
    vi.resetModules();
    const fetchMock = vi.fn().mockResolvedValue(new Response(null, { status: 204 }));
    vi.stubGlobal("fetch", fetchMock);
    const { authApi } = await import("./auth-api");
    const { tokenStorage } = await import("@shared/api/token-storage");
    tokenStorage.set("access-only");

    await authApi.logout();
    expect(fetchMock.mock.calls[0]?.[0]).toBe("https://api.example.test/auth/browser/logout");
    expect(fetchMock.mock.calls[0]?.[1]).toMatchObject({ credentials: "include" });
    expect(tokenStorage.get()).toBeNull();
  });
});
