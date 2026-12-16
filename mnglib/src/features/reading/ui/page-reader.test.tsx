import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";

import { PageReader } from "./page-reader";

const pages = [1, 2, 3, 4].map((number) => ({
  number,
  url: `https://media.test/${number}.webp?signed`,
  width: 800,
  height: 1200,
}));

const shown = () => screen.getByRole("img").getAttribute("src");

afterEach(cleanup);

it("shows the real page and turns it with buttons and arrow keys", async () => {
  const onProgress = vi.fn();
  render(<PageReader pages={pages} title="Berserk" onProgress={onProgress} />);
  expect(shown()).toBe(pages[0].url);
  expect(onProgress).not.toHaveBeenCalled(); // opening is not reading

  await userEvent.setup().click(screen.getByRole("button", { name: "Next page" }));
  expect(shown()).toBe(pages[1].url);
  fireEvent.keyDown(screen.getByTestId("page"), { key: "ArrowRight" });
  expect(shown()).toBe(pages[2].url);
  fireEvent.keyDown(screen.getByTestId("page"), { key: "ArrowLeft" });
  expect(shown()).toBe(pages[1].url);
  expect(onProgress.mock.calls).toEqual([[50], [75], [50]]);
});

it("turns pages with a swipe on touch screens", () => {
  render(<PageReader pages={pages} title="Berserk" />);
  const swipe = (from: number, to: number) => {
    fireEvent.touchStart(screen.getByTestId("page"), { changedTouches: [{ clientX: from }] });
    fireEvent.touchEnd(screen.getByTestId("page"), { changedTouches: [{ clientX: to }] });
  };
  swipe(200, 80);
  expect(shown()).toBe(pages[1].url);
  swipe(80, 200);
  expect(shown()).toBe(pages[0].url);
  swipe(100, 110); // a tap is not a swipe
  expect(shown()).toBe(pages[0].url);
});

it("resumes on the saved page and starts a finished chapter over", () => {
  render(<PageReader pages={pages} title="Berserk" startPercent={75} />);
  expect(shown()).toBe(pages[2].url);
  cleanup();
  render(<PageReader pages={pages} title="Berserk" startPercent={100} />);
  expect(shown()).toBe(pages[0].url);
});

it("can show the whole chapter as a long strip", async () => {
  render(<PageReader pages={pages} title="Berserk" />);
  await userEvent.setup().click(screen.getByRole("button", { name: "Long Strip" }));
  expect(screen.getAllByRole("img")).toHaveLength(4);
});

it("reports an image that stopped loading", () => {
  const onImageError = vi.fn();
  render(<PageReader pages={pages} title="Berserk" onImageError={onImageError} />);
  fireEvent.error(screen.getByRole("img"));
  expect(onImageError).toHaveBeenCalledOnce();
});
