import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const { getCatalogEntry, getEpisodeComments, getResume, replace } = vi.hoisted(() => ({
  getCatalogEntry: vi.fn(),
  getResume: vi.fn(),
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
vi.mock("@features/playback", () => ({
  playbackApi: { getResume },
  EpisodeList: ({ onSelect }: { onSelect: (episode: number) => void }) => (
    <button type="button" onClick={() => onSelect(5)}>pick 5</button>
  ),
  EpisodePlayer: ({ episode, startAtPercent }: { episode: number; startAtPercent: number }) => (
    <p>player {episode} from {startAtPercent}</p>
  ),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }) }));

import { WatchView } from "./watch-view";

beforeEach(() => {
  getCatalogEntry.mockReset();
  getEpisodeComments.mockReset().mockResolvedValue([]);
  getResume.mockReset().mockResolvedValue(null);
  replace.mockReset();
});

afterEach(cleanup);

it("loads the entry in the browser", async () => {
  getCatalogEntry.mockResolvedValue({ id: 1, title: "Frieren", episodes: 28, color: "#111" });
  render(<WatchView id={1} />);

  expect(await screen.findByText("Frieren")).toBeInTheDocument();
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

it("continues the episode the viewer left unfinished", async () => {
  getCatalogEntry.mockResolvedValue({ id: 1, title: "Frieren", episodes: 28, color: "#111" });
  getResume.mockResolvedValue({ episode: 3, progress: 40 });
  render(<WatchView id={1} />);

  expect(await screen.findByText("player 3 from 40")).toBeInTheDocument();
  await userEvent.setup().click(screen.getByRole("button", { name: "pick 5" }));
  expect(screen.getByText("player 5 from 0")).toBeInTheDocument();
});

it("still plays when the saved position cannot be read", async () => {
  getCatalogEntry.mockResolvedValue({ id: 1, title: "Frieren", episodes: 28, color: "#111" });
  getResume.mockRejectedValue(new Error("activity down"));
  render(<WatchView id={1} />);

  expect(await screen.findByText("player 1 from 0")).toBeInTheDocument();
});
