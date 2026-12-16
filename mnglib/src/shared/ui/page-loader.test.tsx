import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";

import { ApiError } from "@shared/api";

import { AsyncError } from "./page-loader";

afterEach(cleanup);

it("asks a visitor to sign in instead of reporting a failure", () => {
  render(<AsyncError error={new ApiError(401, "unauthorized")} onRetry={() => {}} />);
  expect(screen.getByRole("link", { name: "Sign in" })).toHaveAttribute("href", "/login");
  expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
});

it("keeps the retry for any other failure", () => {
  render(<AsyncError error={new ApiError(500, "boom")} onRetry={() => {}} />);
  expect(screen.getByRole("button", { name: "Retry" })).toBeVisible();
});
