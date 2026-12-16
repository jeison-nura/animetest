import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { ApiError } from "@shared/api";

const { list, decide } = vi.hoisted(() => ({ list: vi.fn(), decide: vi.fn() }));

vi.mock("../api/moderation-api", () => ({ moderationApi: { list, decide } }));
vi.mock("@features/reading", () => ({
  PagePreview: ({ sourceId }: { sourceId: number }) => <p>pages of {sourceId}</p>,
}));
vi.mock("@features/playback", () => ({
  VideoPlayer: ({ sourceId }: { sourceId: number }) => <p>preview {sourceId}</p>,
}));

import { ModerationQueue } from "./moderation-queue";

const source = {
  id: 7,
  providerName: "Night Scans",
  entryId: 3,
  kind: "episode",
  number: 12,
  language: "es",
  format: "hls",
  status: "ready",
};

beforeEach(() => {
  list.mockReset().mockResolvedValue([source]);
  decide.mockReset().mockResolvedValue(undefined);
});

afterEach(cleanup);

it("approves a pending source and reloads the queue", async () => {
  render(<ModerationQueue />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "Approve" }));
  expect(list).toHaveBeenCalledWith("pending_review");
  expect(decide).toHaveBeenCalledWith(7, "approve", undefined);
  expect(list).toHaveBeenCalledTimes(2);
});

it("asks for a reason before rejecting", async () => {
  const user = userEvent.setup();
  render(<ModerationQueue />);
  await user.click(await screen.findByRole("button", { name: "Reject" }));
  const confirm = screen.getByRole("button", { name: "Confirm reject" });
  expect(confirm).toHaveProperty("disabled", true);
  await user.type(screen.getByLabelText("Reason"), "Wrong episode");
  await user.click(confirm);
  expect(decide).toHaveBeenCalledWith(7, "reject", "Wrong episode");
});

it("offers takedown for approved sources", async () => {
  const user = userEvent.setup();
  render(<ModerationQueue />);
  await user.click(await screen.findByRole("button", { name: "Approved" }));
  expect(await screen.findByRole("button", { name: "Take down" })).toBeTruthy();
  expect(list).toHaveBeenLastCalledWith("approved");
});

it("does not offer to approve media that is still processing", async () => {
  list.mockResolvedValue([{ ...source, status: "processing" }]);
  render(<ModerationQueue />);
  expect(await screen.findByRole("button", { name: "Approve" })).toHaveProperty("disabled", true);
});

it("explains a refused decision", async () => {
  decide.mockRejectedValue(new ApiError(409, "conflict"));
  render(<ModerationQueue />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "Approve" }));
  expect((await screen.findByRole("alert")).textContent).toContain("changed");
});

it("lets the admin watch a video before deciding", async () => {
  render(<ModerationQueue />);
  await userEvent.setup().click(await screen.findByRole("button", { name: "Preview" }));
  expect(screen.getByText("preview 7")).toBeTruthy();
});

it("tells a non-admin they cannot moderate", async () => {
  list.mockRejectedValue(new ApiError(403, "forbidden"));
  render(<ModerationQueue />);
  expect((await screen.findByRole("alert")).textContent).toContain("admin role");
});
