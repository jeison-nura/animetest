import { readFileSync } from "node:fs";

import { expect, test, type Browser, type Page } from "@playwright/test";

// Same setup as moderation.spec.ts, plus a short video with H.264 video and audio:
//   ffmpeg -f lavfi -i testsrc=size=640x360:duration=20 -f lavfi -i sine=duration=20 -pix_fmt yuv420p sample.mp4
//   E2E_VIDEO_FILE=sample.mp4
// The browser needs H.264; set E2E_CHANNEL=chrome or msedge if the bundled one cannot play it.
const api = process.env.E2E_API_URL;
const adminEmail = process.env.E2E_ADMIN_EMAIL;
const publisherEmail = process.env.E2E_PUBLISHER_EMAIL;
const password = process.env.E2E_PASSWORD;
const videoFile = process.env.E2E_VIDEO_FILE;

test.skip(!api || !adminEmail || !publisherEmail || !password || !videoFile, "needs the real stack");
test.use({ ignoreHTTPSErrors: true, channel: process.env.E2E_CHANNEL });

const ENTRY_ID = 1;
const EPISODE = 2;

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

const currentTime = (page: Page) => page.locator("video").evaluate((v: HTMLVideoElement) => v.currentTime);

async function play(page: Page) {
  await page.locator("video").evaluate((v: HTMLVideoElement) => {
    v.muted = true;
    return v.play();
  });
  await expect.poll(() => currentTime(page), { timeout: 20_000 }).toBeGreaterThan(0.5);
}

test("upload, review, watch, resume and take down", async ({ browser }) => {
  test.setTimeout(180_000);
  const stamp = Date.now();
  const name = `Playback ${stamp}`;
  const viewerEmail = `viewer-${stamp}@mnglib.io`;
  const admin = await signedIn(browser, adminEmail!);

  // Publisher: register, upload and wait for the transcode.
  const provider = await call(admin, publisherEmail!, "POST", "/providers", { slug: `play-${stamp}`, name, kind: "scan" });
  expect(provider.status).toBe(201);
  const source = await call(admin, publisherEmail!, "POST", "/provider/sources", {
    providerSlug: `play-${stamp}`, entryId: ENTRY_ID, kind: "episode", number: EPISODE, language: "es", format: "hls",
  });
  expect(source.status).toBe(201);
  const job = await call(admin, publisherEmail!, "POST", "/uploads", { sourceId: source.body.id, filename: "sample.mp4" });
  expect(job.status).toBe(202);
  const put = await admin.evaluate(async ({ url, data }) => {
    const bytes = Uint8Array.from(atob(data), (c) => c.charCodeAt(0));
    return (await fetch(url, { method: "PUT", body: bytes })).status;
  }, { url: job.body.uploadUrl as string, data: readFileSync(videoFile!).toString("base64") });
  expect(put).toBe(200);
  expect((await call(admin, publisherEmail!, "POST", `/uploads/${job.body.jobId}/complete`)).status).toBe(200);
  await expect
    .poll(async () => (await call(admin, publisherEmail!, "GET", `/uploads/${job.body.jobId}`)).body.state, {
      timeout: 120_000, intervals: [2_000],
    })
    .toBe("completed");

  // A viewer sees nothing before approval.
  const master = `/sources/media/${source.body.id}/hls/master.m3u8`;
  await admin.evaluate(async ({ api, email, password }) => {
    await fetch(`${api}/auth/register`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ email, username: email.split("@")[0].replace("-", ""), password }),
    });
  }, { api, email: viewerEmail, password });
  expect((await call(admin, viewerEmail, "GET", master)).status).toBe(404);

  // Admin: preview, then approve.
  await admin.goto("/admin/moderation");
  const row = admin.getByRole("listitem").filter({ hasText: name });
  await row.getByRole("button", { name: "Preview" }).click();
  await play(admin);
  await row.getByRole("button", { name: "Approve" }).click();
  await expect(row).toHaveCount(0);

  // Viewer: watch from private storage and leave halfway.
  const viewer = await signedIn(browser, viewerEmail);
  await viewer.goto(`/watch/${ENTRY_ID}`);
  await viewer.getByRole("button", { name: `Episode ${EPISODE}`, exact: true }).click();
  await viewer.getByRole("button", { name: new RegExp(name) }).click();
  await play(viewer);
  const saved = viewer.waitForResponse((r) => r.url().endsWith("/me/progress") && r.status() === 204);
  await viewer.locator("video").evaluate((v: HTMLVideoElement) => {
    v.currentTime = 10;
    return new Promise<void>((done) => v.addEventListener("seeked", () => { v.pause(); done(); }, { once: true }));
  });
  await saved;

  // Another session continues from there.
  const again = await signedIn(browser, viewerEmail);
  await again.goto(`/watch/${ENTRY_ID}`);
  await expect(again.getByRole("heading", { name: `Episode ${EPISODE}` })).toBeVisible();
  await again.getByRole("button", { name: new RegExp(name) }).click();
  await expect.poll(() => currentTime(again), { timeout: 20_000 }).toBeGreaterThan(8);

  // Takedown applies to the next playlist request.
  expect((await call(admin, viewerEmail, "GET", master)).status).toBe(200);
  const takedown = await call(admin, adminEmail!, "POST", `/admin/sources/${source.body.id}/takedown`, { reason: "rights" });
  expect(takedown.status).toBe(204);
  expect((await call(admin, viewerEmail, "GET", master)).status).toBe(404);
});
