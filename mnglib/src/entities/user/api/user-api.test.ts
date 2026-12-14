import { afterEach, describe, expect, it, vi } from "vitest";

afterEach(() => {
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  vi.resetModules();
});

// Response bodies here are the shapes the backend services send.
const anime = { id: 1, kind: "anime", title: "Frieren", rating: 9.4, year: 2023, genres: [], color: "#111", episodes: 28 };
const manga = { id: 2, kind: "manga", title: "Berserk", rating: 9.5, year: 1989, genres: [], color: "#222", chapters: 374 };

function backend(routes: Record<string, unknown>) {
  vi.stubEnv("NEXT_PUBLIC_API_URL", "https://api.example.test");
  vi.resetModules();
  const fetchMock = vi.fn((url: string) => {
    const path = url.replace("https://api.example.test", "");
    return Promise.resolve(
      path in routes
        ? new Response(JSON.stringify(routes[path]), { status: 200 })
        : new Response("{}", { status: 404 })
    );
  });
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

describe("real backend contract", () => {
  it("joins list rows with catalog entries and drops unknown or unsupported ones", async () => {
    backend({
      "/me/lists/anime": [
        { catalogId: 1, status: "completed" },
        { catalogId: 99, status: "inProgress" },
        { catalogId: 1, status: "planned" },
        { catalogId: 1, status: "dropped" },
      ],
      "/catalog/entries?ids=1%2C99": [anime],
    });
    const { userApi } = await import("./user-api");

    await expect(userApi.getMyAnimeList()).resolves.toEqual([
      { entry: anime, status: "completed" },
      { entry: anime, status: "planned" },
    ]);
  });

  it("does not ask the catalog for an empty list", async () => {
    const fetchMock = backend({ "/me/lists/manga": [] });
    const { userApi } = await import("./user-api");

    await expect(userApi.getMyMangaList()).resolves.toEqual([]);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("asks for at most 100 ids per catalog request", async () => {
    const rows = Array.from({ length: 101 }, (_, index) => ({ catalogId: index + 1, status: "completed" }));
    const ids = (from: number, count: number) =>
      encodeURIComponent(Array.from({ length: count }, (_, index) => from + index).join(","));
    backend({
      "/me/lists/manga": rows,
      [`/catalog/entries?ids=${ids(1, 100)}`]: [manga],
      [`/catalog/entries?ids=${ids(101, 1)}`]: [],
    });
    const { userApi } = await import("./user-api");

    await expect(userApi.getMyMangaList()).resolves.toHaveLength(1);
  });

  it("builds continue-watching cards from progress and catalog data", async () => {
    backend({
      "/me/continue-watching": [{ catalogId: 1, episode: "Episode 3", progress: 40, provider: "x" }],
      "/catalog/entries?ids=1": [anime],
    });
    const { catalogApi } = await import("@entities/catalog/api/catalog-api");

    await expect(catalogApi.getContinueWatching()).resolves.toEqual([
      { id: 1, catalogId: 1, title: "Frieren", episode: "Episode 3", progress: 40, totalEps: 28, color: "#111" },
    ]);
  });

  it("adds initials to the profile", async () => {
    backend({ "/me/profile": { id: "u-1", username: "anime senpai", handle: "anime senpai", email: "a@b.io" } });
    const { userApi } = await import("./user-api");

    await expect(userApi.getProfile()).resolves.toMatchObject({ id: "u-1", initials: "AS" });
  });

  it("returns no comments because the backend has no comments yet", async () => {
    const fetchMock = backend({});
    const { commentsApi } = await import("@features/episode-interactions/api/comments-api");

    await expect(commentsApi.getEpisodeComments(1)).resolves.toEqual([]);
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
