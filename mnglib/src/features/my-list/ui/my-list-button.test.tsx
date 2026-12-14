import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { ApiError } from "@shared/api";

const { list, add, remove, push } = vi.hoisted(() => ({
  list: vi.fn(),
  add: vi.fn(),
  remove: vi.fn(),
  push: vi.fn(),
}));

vi.mock("../api/my-list-api", () => ({ myListApi: { list, add, remove } }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));

import { MyListProvider } from "../model/my-list-context";
import { MyListButton } from "./my-list-button";

beforeEach(() => {
  [list, add, remove, push].forEach((mock) => mock.mockReset());
  add.mockResolvedValue(undefined);
  remove.mockResolvedValue(undefined);
});
afterEach(cleanup);

async function renderButton() {
  render(
    <MyListProvider>
      <MyListButton catalogId={7} kind="anime" title="Frieren" />
    </MyListProvider>
  );
  const button = screen.getByRole("button");
  await waitFor(() => expect(button).toBeEnabled());
  return button;
}

it("saves a title that is not in the list", async () => {
  list.mockResolvedValue([]);
  const button = await renderButton();
  await userEvent.setup().click(button);
  expect(add).toHaveBeenCalledWith(7, "anime");
  expect(button).toHaveAccessibleName("Remove Frieren from My List");
  expect(button).toHaveAttribute("aria-pressed", "true");
});

it("removes a title already saved, without adding it again", async () => {
  list.mockResolvedValue([7]);
  const button = await renderButton();
  await userEvent.setup().click(button);
  expect(remove).toHaveBeenCalledWith(7);
  expect(add).not.toHaveBeenCalled();
  expect(button).toHaveAttribute("aria-pressed", "false");
});

it("sends a visitor to sign in", async () => {
  list.mockRejectedValue(new ApiError(401, "unauthorized"));
  const button = await renderButton();
  await userEvent.setup().click(button);
  expect(push).toHaveBeenCalledWith("/login");
  expect(add).not.toHaveBeenCalled();
});

it("does not claim to have saved when the server fails", async () => {
  list.mockResolvedValue([]);
  add.mockRejectedValue(new ApiError(500, "boom"));
  const button = await renderButton();
  await userEvent.setup().click(button);
  expect(button).toHaveAttribute("aria-pressed", "false");
  expect(button).toHaveAccessibleName("Could not update My List. Try again");
});
