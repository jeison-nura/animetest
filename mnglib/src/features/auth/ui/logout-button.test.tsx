import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const { logout, replace } = vi.hoisted(() => ({
  logout: vi.fn(),
  replace: vi.fn(),
}));

vi.mock("../api/auth-api", () => ({ authApi: { logout } }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace }) }));

import { LogoutButton } from "./logout-button";

beforeEach(() => {
  logout.mockReset();
  replace.mockReset();
});

afterEach(cleanup);

it("revokes the session before navigating to login", async () => {
  logout.mockResolvedValue(undefined);
  render(<LogoutButton />);
  await userEvent.setup().click(screen.getByRole("button", { name: "Sign out" }));
  expect(logout).toHaveBeenCalledOnce();
  expect(replace).toHaveBeenCalledWith("/login");
});

it("does not claim sign-out if server revocation fails", async () => {
  logout.mockRejectedValue(new Error("unavailable"));
  render(<LogoutButton />);
  await userEvent.setup().click(screen.getByRole("button", { name: "Sign out" }));
  expect(replace).not.toHaveBeenCalled();
  expect(screen.getByRole("alert")).toHaveTextContent("Could not sign out");
});
