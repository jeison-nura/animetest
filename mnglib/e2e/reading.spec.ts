import { readFileSync } from "node:fs";

import { expect, test, type Browser, type Page } from "@playwright/test";

// Same setup as moderation.spec.ts, plus E2E_CHAPTER_FILE: a .cbz with three page images.
const api = process.env.E2E_API_URL;
const adminEmail = process.env.E2E_ADMIN_EMAIL;
const publisherEmail = process.env.E2E_PUBLISHER_EMAIL;
const password = process.env.E2E_PASSWORD;
const chapterFile = process.env.E2E_CHAPTER_FILE;

test.skip(!api || !adminEmail || !publisherEmail || !password || !chapterFile, "needs the real stack");
test.use({ ignoreHTTPSErrors: true });

const ENTRY_ID = 15;
const CHAPTER = 2;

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
      const text = await response.text();
      return { status: response.status, body: text.startsWith("{") || text.startsWith("[") ? JSON.parse(text) : text };
    },
    { api, email, password, method, path, body }
  );
}

async function signedIn(browser: Browser, email: string) {
  const context = await browser.newContext({ ignoreHTTPSErrors: true, baseURL: process.env.E2E_BASE_URL });
  const page = await context.newPage();
  await page.goto("/login");
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(password!);
  await page.locator("button[type=submit]").click();
  await page.waitForURL((url) => !url.pathname.startsWith("/login"));
  return page;
}

// The image really came from storage, it is not a broken link.
const loaded = (page: Page, alt: RegExp) =>
  expect
    .poll(() => page.getByRole("img", { name: alt }).evaluate((img: HTMLImageElement) => img.naturalWidth), { timeout: 20_000 })
    .toBeGreaterThan(0);

test("upload a chapter, review it, read it on a phone and resume", async ({ browser }) => {
  test.setTimeout(180_000);
  const stamp = Date.now();
  const name = `Reading ${stamp}`;
  const viewerEmail = `reader-${stamp}@mnglib.io`;
  const admin = await signedIn(browser, adminEmail!);

  const provider = await call(admin, publisherEmail!, "POST", "/providers", { slug: `read-${stamp}`, name, kind: "scan" });
  expect(provider.status).toBe(201);
  const source = await call(admin, publisherEmail!, "POST", "/provider/sources", {
    providerSlug: `read-${stamp}`, entryId: ENTRY_ID, kind: "chapter", number: CHAPTER, language: "es", format: "images",
  });
  expect(source.status).toBe(201);
  const job = await call(admin, publisherEmail!, "POST", "/uploads", { sourceId: source.body.id, filename: "chapter.cbz" });
  expect(job.status).toBe(202);
  const put = await admin.evaluate(async ({ url, data }) => {
    const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
    return (await fetch(url, { method: "PUT", body: bytes })).status;
  }, { url: job.body.uploadUrl as string, data: readFileSync(chapterFile!).toString("base64") });
  expect(put).toBe(200);
  expect((await call(admin, publisherEmail!, "POST", `/uploads/${job.body.jobId}/complete`)).status).toBe(200);
  await expect
    .poll(async () => (await call(admin, publisherEmail!, "GET", `/uploads/${job.body.jobId}`)).body.state, {
      timeout: 120_000, intervals: [2_000],
    })
    .toBe("completed");

  await admin.evaluate(async ({ api, email, password }) => {
    await fetch(`${api}/auth/register`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, username: email.split("@")[0].replace("-", ""), password }),
    });
  }, { api, email: viewerEmail, password });
  const pagesPath = `/sources/media/${source.body.id}/pages`;
  expect((await call(admin, viewerEmail, "GET", pagesPath)).status).toBe(404);

  await admin.goto("/admin/moderation");
  const row = admin.getByRole("listitem").filter({ hasText: name });
  await row.getByRole("button", { name: "Preview" }).click();
  await loaded(admin, /page 1$/);
  await row.getByRole("button", { name: "Approve" }).click();
  await expect(row).toHaveCount(0);

  const phone = async () => {
    const page = await signedIn(browser, viewerEmail);
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto(`/read/${ENTRY_ID}`);
    return page;
  };
  const viewer = await phone();
  await viewer.getByRole("button", { name: `Chapter ${CHAPTER}`, exact: true }).click();
  await viewer.getByRole("button", { name: new RegExp(name) }).click();
  await loaded(viewer, /page 1$/);
  const saved = viewer.waitForResponse((r) => r.url().endsWith("/me/progress") && r.status() === 204);
  await viewer.getByRole("button", { name: "Next page" }).click();
  await loaded(viewer, /page 2$/);
  await saved;
  // Nothing forces sideways scrolling on a phone.
  expect(await viewer.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);

  const again = await phone();
  await expect(again.getByRole("heading", { name: `Chapter ${CHAPTER}` })).toBeVisible();
  await again.getByRole("button", { name: new RegExp(name) }).click();
  await loaded(again, /page 2$/);

  const takedown = await call(admin, adminEmail!, "POST", `/admin/sources/${source.body.id}/takedown`, { reason: "rights" });
  expect(takedown.status).toBe(204);
  expect((await call(admin, viewerEmail, "GET", pagesPath)).status).toBe(404);
});
