import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const { getCatalogEntry, getEpisodeComments, replace } = vi.hoisted(() => ({
  getCatalogEntry: vi.fn(),
  getEpisodeComments: vi.fn(),
  replace: vi.fn(),
}));

vi.mock("@entities/catalog", () => ({
  catalogApi: { getCatalogEntry },
  RelatedAdaptationSection: () => null,
}));
vi.mock("@features/episode-interactions", () => ({
  commentsApi: { getEpisodeComments },
  CommentsSection: () => null,
  EpisodeRating: () => null,
}));
vi.mock("@widgets/episode-list", () => ({ EpisodeList: () => null }));
vi.mock("@widgets/video-player", () => ({ VideoPlayer: () => null }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }) }));

import { WatchView } from "./watch-view";

beforeEach(() => {
  getCatalogEntry.mockReset();
  getEpisodeComments.mockReset().mockResolvedValue([]);
  replace.mockReset();
});

afterEach(cleanup);

it("loads the entry in the browser", async () => {
  getCatalogEntry.mockResolvedValue({ id: 1, title: "Frieren", episodes: 28, color: "#111" });
  render(<WatchView id={1} />);

  expect(await screen.findByText("Frieren · Subbed")).toBeInTheDocument();
});

it("sends manga to the reader", async () => {
  getCatalogEntry.mockResolvedValue({ id: 2, title: "Berserk", chapters: 374, color: "#111" });
  render(<WatchView id={2} />);

  await vi.waitFor(() => expect(replace).toHaveBeenCalledWith("/read/2"));
});

it("offers a retry when loading fails", async () => {
  getCatalogEntry.mockRejectedValue(new Error("boom"));
  render(<WatchView id={1} />);

  expect(await screen.findByRole("button", { name: "Retry" })).toBeInTheDocument();
});
