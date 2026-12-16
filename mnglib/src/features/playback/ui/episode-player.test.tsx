import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const { listSources, saveProgress } = vi.hoisted(() => ({
  listSources: vi.fn(),
  saveProgress: vi.fn(),
}));

vi.mock("../api/playback-api", () => ({ playbackApi: { listSources, saveProgress } }));
vi.mock("./video-player", () => ({
  VideoPlayer: ({ sourceId, onProgress }: { sourceId: number; onProgress: (pct: number) => void }) => (
    <button type="button" onClick={() => onProgress(40)}>playing source {sourceId}</button>
  ),
}));

import { EpisodePlayer } from "./episode-player";

const sources = [
  { id: 1, providerName: "Alpha", language: "es", quality: "1080" },
  { id: 2, providerName: "Beta", language: "en" },
];

beforeEach(() => {
  listSources.mockReset().mockResolvedValue(sources);
  saveProgress.mockReset().mockResolvedValue(undefined);
});

afterEach(cleanup);

it("plays the first provider and lets the viewer switch", async () => {
  render(<EpisodePlayer entryId={3} episode={12} title="Frieren" />);
  expect(await screen.findByRole("button", { name: "playing source 1" })).toBeTruthy();
  expect(listSources).toHaveBeenCalledWith(3, 12);
  await userEvent.setup().click(screen.getByRole("button", { name: /Beta/ }));
  expect(screen.getByRole("button", { name: "playing source 2" })).toBeTruthy();
});

it("records progress for the episode and provider being watched", async () => {
  render(<EpisodePlayer entryId={3} episode={12} title="Frieren" />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "playing source 1" }));
  expect(saveProgress).toHaveBeenCalledWith({
    catalogId: 3, episode: "Episode 12", progress: 40, provider: "Alpha",
  });
});

it("says when an episode has no source", async () => {
  listSources.mockResolvedValue([]);
  render(<EpisodePlayer entryId={3} episode={12} title="Frieren" />);
  expect(await screen.findByText("No source is available for this episode yet.")).toBeTruthy();
});

it("offers a retry when sources cannot be loaded", async () => {
  listSources.mockRejectedValue(new Error("down"));
  render(<EpisodePlayer entryId={3} episode={12} title="Frieren" />);
  expect(await screen.findByRole("button", { name: "Retry" })).toBeTruthy();
});
