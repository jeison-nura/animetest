import { expect, test } from "@playwright/test";

test.describe("home", () => {
  test("redirects the root route to /home", async ({ page }) => {
    await page.goto("/");
    await expect(page).toHaveURL(/\/home$/);
  });

  test("renders the main navigation and content rows in mock mode", async ({
    page,
  }) => {
    await page.goto("/home");

    await expect(
      page.getByRole("navigation", { name: "Main navigation" })
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Top Picks For You" })
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Trending Now" })
    ).toBeVisible();
  });
});
