import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { RegisterForm } from "./register-form";

describe("RegisterForm", () => {
  afterEach(cleanup);

  it("does not flag errors before the first submit", () => {
    render(<RegisterForm />);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("validates passwords and submits only registration fields", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<RegisterForm onSubmit={onSubmit} />);

    await user.type(screen.getByLabelText("Email"), "reader@example.com");
    await user.type(screen.getByLabelText("Username"), "reader_1");
    await user.type(screen.getByLabelText("Password", { exact: true }), "password123");
    await user.type(screen.getByLabelText("Confirm password"), "different");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(screen.getByRole("alert")).toHaveTextContent("Passwords do not match.");
    expect(onSubmit).not.toHaveBeenCalled();

    await user.clear(screen.getByLabelText("Confirm password"));
    await user.type(screen.getByLabelText("Confirm password"), "password123");
    await user.click(screen.getByRole("button", { name: "Create account" }));
    expect(onSubmit).toHaveBeenCalledWith({
      email: "reader@example.com",
      username: "reader_1",
      password: "password123",
    });
  });
});
