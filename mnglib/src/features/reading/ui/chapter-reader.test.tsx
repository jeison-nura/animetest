import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { ApiError } from "@shared/api";

const { listSources, saveProgress, getStream, getPages } = vi.hoisted(() => ({
  listSources: vi.fn(),
  saveProgress: vi.fn(),
  getStream: vi.fn(),
  getPages: vi.fn(),
}));

vi.mock("@features/playback", async () => ({
  playbackApi: { listSources, saveProgress, getStream },
  ProviderPicker: (await import("../../playback/ui/provider-picker")).ProviderPicker,
}));
vi.mock("../api/reading-api", () => ({ readingApi: { getPages } }));

import { ChapterReader } from "./chapter-reader";

const page = (source: number, number: number, signature = "a") => ({
  number,
  url: `https://media.test/${source}/${number}.webp?${signature}`,
  width: 800,
  height: 1200,
});

beforeEach(() => {
  listSources.mockReset().mockResolvedValue([
    { id: 1, providerName: "Alpha", language: "es", format: "images" },
    { id: 2, providerName: "Beta", language: "en", format: "images" },
  ]);
  saveProgress.mockReset().mockResolvedValue(undefined);
  getStream.mockReset();
  getPages.mockReset().mockImplementation(async (id: number) => [page(id, 1), page(id, 2)]);
});

afterEach(cleanup);

const image = () => screen.findByRole("img");

it("reads the first provider, switches, and records the chapter", async () => {
  const user = userEvent.setup();
  render(<ChapterReader entryId={4} chapter={7} title="Berserk" />);
  expect((await image()).getAttribute("src")).toContain("/1/1.webp");
  expect(listSources).toHaveBeenCalledWith(4, 7, "chapter");

  await user.click(screen.getByRole("button", { name: /Beta/ }));
  await vi.waitFor(() => expect(screen.getByRole("img").getAttribute("src")).toContain("/2/1.webp"));
  await user.click(screen.getByRole("button", { name: "Next page" }));
  expect(saveProgress).toHaveBeenCalledWith({
    catalogId: 4, episode: "Chapter 7", progress: 100, provider: "Beta",
  });
});

it("fetches fresh URLs once when the signed ones expire", async () => {
  render(<ChapterReader entryId={4} chapter={7} title="Berserk" />);
  const first = await image();
  getPages.mockResolvedValue([page(1, 1, "b"), page(1, 2, "b")]);
  fireEvent.error(first);
  await vi.waitFor(() => expect(screen.getByRole("img").getAttribute("src")).toContain("?b"));
  fireEvent.error(screen.getByRole("img"));
  expect(getPages).toHaveBeenCalledTimes(2);
});

it("links out for chapters hosted elsewhere", async () => {
  listSources.mockResolvedValue([{ id: 3, providerName: "Ext", language: "es", format: "link" }]);
  getStream.mockResolvedValue({ format: "link", url: "https://example.com/c7" });
  render(<ChapterReader entryId={4} chapter={7} title="Berserk" />);
  const link = await screen.findByRole("link", { name: /open chapter/i });
  expect(link.getAttribute("href")).toBe("https://example.com/c7");
  expect(getPages).not.toHaveBeenCalled();
});

it("explains a missing or withdrawn chapter", async () => {
  getPages.mockRejectedValue(new ApiError(404, "gone"));
  render(<ChapterReader entryId={4} chapter={7} title="Berserk" />);
  expect((await screen.findByRole("alert")).textContent).toContain("no longer available");

  cleanup();
  listSources.mockResolvedValue([]);
  render(<ChapterReader entryId={4} chapter={8} title="Berserk" />);
  expect(await screen.findByText("No source is available for this chapter yet.")).toBeTruthy();
});
