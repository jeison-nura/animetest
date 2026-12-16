import { describe, expect, it } from "vitest";

import { getInitials } from "./get-initials";

describe("getInitials", () => {
  it("returns the first letter of each word", () => {
    expect(getInitials("Attack on Titan")).toBe("AoT");
  });

  it("caps the result at three characters by default", () => {
    expect(getInitials("One Piece Film Red")).toBe("OPF");
  });

  it("respects a custom maximum", () => {
    expect(getInitials("Fullmetal Alchemist", 2)).toBe("FA");
  });

  it("returns an empty string for empty input", () => {
    expect(getInitials("")).toBe("");
  });
});
