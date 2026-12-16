import { expect, test, type Page } from "@playwright/test";

// Needs the compose stack and two accounts whose roles an operator granted
// (see "Roles" in backend/README.md):
//   E2E_BASE_URL=https://app.mnglib.localhost E2E_API_URL=https://api.mnglib.localhost
//   E2E_ADMIN_EMAIL=... E2E_PUBLISHER_EMAIL=... E2E_PASSWORD=... pnpm test:e2e moderation
const api = process.env.E2E_API_URL;
const adminEmail = process.env.E2E_ADMIN_EMAIL;
const publisherEmail = process.env.E2E_PUBLISHER_EMAIL;
const password = process.env.E2E_PASSWORD;

test.skip(!api || !adminEmail || !publisherEmail || !password, "needs the real stack");
test.use({ ignoreHTTPSErrors: true }); // Caddy's local CA

// Calls run inside the page: only the browser is sure to resolve *.localhost.
function call(page: Page, email: string, method: string, path: string, body?: object) {
  return page.evaluate(
    async ({ api, email, password, method, path, body }) => {
      const login = await fetch(`${api}/auth/login`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      });
      const { accessToken } = await login.json();
      const response = await fetch(`${api}${path}`, {
        method,
        headers: { Authorization: `Bearer ${accessToken}`, "Content-Type": "application/json" },
        body: body ? JSON.stringify(body) : undefined,
      });
      return { status: response.status, body: await response.json().catch(() => null) };
    },
    { api, email, password, method, path, body }
  );
}

test("a source is visible only between approval and takedown", async ({ page }) => {
  const stamp = Date.now();
  const name = `E2E Scans ${stamp}`;
  const entryId = stamp % 1_000_000_000;
  const listing = `/sources/entry/${entryId}?kind=episode&number=1`;
  await page.goto("/login");

  const provider = await call(page, publisherEmail!, "POST", "/providers", {
    slug: `e2e-${stamp}`, name, kind: "scan",
  });
  expect(provider.status).toBe(201);
  const source = await call(page, publisherEmail!, "POST", "/provider/sources", {
    providerSlug: `e2e-${stamp}`, entryId, kind: "episode", number: 1,
    language: "es", format: "link", externalUrl: "https://example.com/episode",
  });
  expect(source.status).toBe(201);
  expect((await call(page, publisherEmail!, "GET", listing)).body).toEqual([]);
  const selfApproval = await call(page, publisherEmail!, "POST", `/admin/sources/${source.body.id}/approve`);
  expect(selfApproval.status).toBe(403);

  await page.getByLabel("Email").fill(adminEmail!);
  await page.getByLabel("Password").fill(password!);
  await page.locator("button[type=submit]").click();
  await page.waitForURL((url) => !url.pathname.startsWith("/login"));
  await page.goto("/admin/moderation");

  const row = page.getByRole("listitem").filter({ hasText: name });
  await row.getByRole("button", { name: "Approve" }).click();
  await expect(row).toHaveCount(0);
  expect((await call(page, publisherEmail!, "GET", listing)).body).toHaveLength(1);

  await page.getByRole("button", { name: "Approved", exact: true }).click();
  await row.getByRole("button", { name: "Take down" }).click();
  await row.getByLabel("Reason").fill("rights");
  await row.getByRole("button", { name: "Confirm takedown" }).click();
  await expect(row).toHaveCount(0);
  expect((await call(page, publisherEmail!, "GET", listing)).body).toEqual([]);
});
