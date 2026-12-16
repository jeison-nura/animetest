import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const { hasSession } = vi.hoisted(() => ({ hasSession: vi.fn() }));

vi.mock("../api/auth-api", () => ({ authApi: { hasSession } }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ replace: vi.fn() }) }));

import { SessionButton } from "./session-button";

beforeEach(() => hasSession.mockReset());
afterEach(cleanup);

it("offers sign-in, not sign-out, to a visitor", async () => {
  hasSession.mockResolvedValue(false);
  render(<SessionButton />);
  expect(await screen.findByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/login");
  expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull();
});

it("offers sign-out to a signed-in user", async () => {
  hasSession.mockResolvedValue(true);
  render(<SessionButton />);
  expect(await screen.findByRole("button", { name: "Sign out" })).toBeVisible();
  expect(screen.queryByRole("link", { name: "Sign in" })).toBeNull();
});
