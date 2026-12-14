import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { ApiError } from "@shared/api";

vi.mock("@entities/catalog", () => ({
  catalogApi: {
    getHeroSlides: () => Promise.resolve([]),
    getContinueWatching: () => Promise.reject(new ApiError(401, "unauthorized")),
    getTopPicks: () => Promise.resolve([]),
    getTrending: () => Promise.resolve([]),
    getTopManga: () => Promise.resolve([]),
  },
  ContinueWatchingCard: () => null,
  MediaCard: () => null,
}));

import { HomeView } from "./home-view";

afterEach(cleanup);

it("shows the catalog to a visitor without the personal row", async () => {
  render(<HomeView />);
  expect(await screen.findByRole("heading", { name: "Trending Now" })).toBeVisible();
  expect(screen.queryByRole("heading", { name: "Continue Watching" })).toBeNull();
});
