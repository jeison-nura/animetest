import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { ApiError, tokenStorage } from "@shared/api";

const { getStream, loadSource, destroy, on, configs, supported } = vi.hoisted(() => ({
  on: vi.fn(),
  getStream: vi.fn(),
  loadSource: vi.fn(),
  destroy: vi.fn(),
  configs: [] as { xhrSetup: (xhr: XMLHttpRequest, url: string) => void }[],
  supported: { value: true },
}));

vi.mock("../api/playback-api", () => ({ playbackApi: { getStream } }));
vi.mock("hls.js", () => ({
  default: class {
    static isSupported = () => supported.value;
    static Events = { ERROR: "error", MANIFEST_PARSED: "parsed" };
    static ErrorTypes = { NETWORK_ERROR: "network", MEDIA_ERROR: "media" };
    constructor(config: (typeof configs)[number]) {
      configs.push(config);
    }
    loadSource = loadSource;
    attachMedia = vi.fn();
    on = on;
    once = vi.fn();
    destroy = destroy;
  },
}));

import { VideoPlayer } from "./video-player";

const PLAYLIST = "/sources/media/7/hls/master.m3u8";

beforeEach(() => {
  getStream.mockReset().mockResolvedValue({ format: "hls", url: PLAYLIST });
  loadSource.mockReset();
  destroy.mockReset();
  on.mockReset();
  configs.length = 0;
  supported.value = true;
  tokenStorage.set("token-1");
});

afterEach(cleanup);

it("loads the granted playlist and releases the player on leaving", async () => {
  const { unmount } = render(<VideoPlayer sourceId={7} title="Frieren" />);
  await vi.waitFor(() => expect(loadSource).toHaveBeenCalledWith(`${window.location.origin}${PLAYLIST}`));
  unmount();
  expect(destroy).toHaveBeenCalled();
});

it("sends the access token to the API only, never to the media host", async () => {
  render(<VideoPlayer sourceId={7} title="Frieren" />);
  await vi.waitFor(() => expect(configs).toHaveLength(1));
  const request = (url: string) => {
    const xhr = { open: vi.fn(), setRequestHeader: vi.fn() };
    configs[0].xhrSetup(xhr as unknown as XMLHttpRequest, url);
    return xhr.setRequestHeader.mock.calls;
  };
  expect(request(`${window.location.origin}${PLAYLIST}`)).toEqual([["Authorization", "Bearer token-1"]]);
  expect(request("https://media.example.test/seg.ts?signature=x")).toEqual([]);
});

it("asks for a new grant once when the token or signed URLs expire", async () => {
  render(<VideoPlayer sourceId={7} title="Frieren" />);
  await vi.waitFor(() => expect(loadSource).toHaveBeenCalledOnce());
  const onError = on.mock.calls[0][1] as (event: string, data: object) => void;
  const failure = { fatal: true, type: "network" };

  onError("error", failure);
  await vi.waitFor(() => expect(loadSource).toHaveBeenCalledTimes(2));
  expect(getStream).toHaveBeenCalledTimes(2);

  act(() => onError("error", failure)); // still failing: stop retrying
  expect((await screen.findByRole("alert")).textContent).toContain("could not be played");
  expect(getStream).toHaveBeenCalledTimes(2);
});

it("saves how far the viewer got when they pause", async () => {
  const onProgress = vi.fn();
  render(<VideoPlayer sourceId={7} title="Frieren" onProgress={onProgress} />);
  const video = await screen.findByLabelText("Frieren");
  Object.defineProperty(video, "duration", { value: 200 });
  Object.defineProperty(video, "currentTime", { value: 50, writable: true });
  fireEvent.pause(video);
  expect(onProgress).toHaveBeenCalledWith(25);
});

it("resumes where the viewer left off", async () => {
  render(<VideoPlayer sourceId={7} title="Frieren" startAtPercent={25} />);
  const video = (await screen.findByLabelText("Frieren")) as HTMLVideoElement;
  Object.defineProperty(video, "duration", { value: 200 });
  Object.defineProperty(video, "currentTime", { value: 0, writable: true });
  fireEvent.loadedMetadata(video);
  expect(video.currentTime).toBe(50);
});

it("links out when the source is an external link", async () => {
  getStream.mockResolvedValue({ format: "link", url: "https://example.com/ep" });
  render(<VideoPlayer sourceId={7} title="Frieren" />);
  const link = await screen.findByRole("link", { name: /open episode/i });
  expect(link.getAttribute("href")).toBe("https://example.com/ep");
  expect(loadSource).not.toHaveBeenCalled();
});

it("explains a withdrawn source and an unsupported browser", async () => {
  getStream.mockRejectedValue(new ApiError(404, "gone"));
  render(<VideoPlayer sourceId={7} title="Frieren" />);
  expect((await screen.findByRole("alert")).textContent).toContain("no longer available");

  cleanup();
  getStream.mockResolvedValue({ format: "hls", url: PLAYLIST });
  supported.value = false;
  render(<VideoPlayer sourceId={7} title="Frieren" />);
  expect((await screen.findByRole("alert")).textContent).toContain("browser");
});
