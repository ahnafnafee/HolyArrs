import { expect, test, type Page } from "@playwright/test";
import { qbitPort } from "../fakes/ports.mjs";
import { api } from "../helpers/api.ts";
import { noSidewaysScroll, owner, signIn } from "../helpers/helpers.ts";

// #3214: qBittorrent read with its password and imported stays paused, says so
// on Import and in Setup, and only Resume turns it on.
const shots = process.env.SHOTS;
// Its own address, so a Downloader another test added is not taken for it.
const address = `localhost:${qbitPort}`;

async function bothWidths(page: Page, name: string) {
  if (shots) await page.waitForTimeout(2500); // the loader has faded
  for (const [width, height] of [[390, 844], [1280, 900]] as const) {
    await page.setViewportSize({ width, height });
    await noSidewaysScroll(page);
    if (shots) await page.screenshot({ path: `${shots}/${name}-${width}.png` });
  }
}

test("an imported Downloader stays paused until Resume", async ({ page }) => {
  await signIn(page, owner());
  const call = await api(page);
  type Dl = { id: number; url: string; username: string; health: { state: string } };
  const list = async () => ((await (await call("GET", "/downloaders")).json()).downloaders as Dl[]).filter((d) => d.url === `http://${address}`);
  const state = async () => (await list()).map((d) => `${d.username} ${d.health.state}`);

  // Only this read: earlier tests on the same server leave theirs.
  const forget = async () => {
    for (const x of (await (await call("GET", "/migrate/snapshots")).json()).snapshots ?? []) await call("DELETE", `/migrate/snapshots/${x.id}`);
  };
  await forget();

  // The reporter's way: read qBittorrent with its user name and password, then import.
  await page.goto("/settings/move");
  await page.getByRole("button", { name: "Add an app" }).first().click();
  const sheet = page.getByRole("dialog", { name: /^Add an app$/ });
  await sheet.getByLabel("App", { exact: true }).selectOption("qbittorrent");
  await sheet.getByLabel("Address", { exact: true }).fill(`http://${address}`);
  await sheet.locator("#move-user").fill("admin");
  await sheet.locator("#move-pass").fill("made-up-pass");
  await sheet.getByRole("button", { name: "Add qBittorrent" }).click();
  await expect(sheet).toBeHidden();
  await page.locator("#move-primary").click();
  await expect(page).toHaveURL(/step=choose/);
  await expect(page.locator("#move-primary")).toBeEnabled();
  // The password is kept, so nothing asks for it again.
  await expect(page.getByText("Reconnect 1 Downloader")).toHaveCount(0);
  await page.locator("#move-primary").click();
  await page.getByRole("dialog", { name: "Import 1 item?" }).getByRole("button", { name: "Import", exact: true }).click();
  await expect(page.getByTestId("done-result")).toContainText("Imported", { timeout: 30_000 });
  expect(await state()).toEqual(["admin paused"]);

  const donePage = page.url();

  // Done says it still needs you, also after a reload.
  await page.reload();
  const todo = page.locator("#move-todo");
  await expect(todo).toContainText("qBittorrent");
  await expect(todo).toContainText("Paused");
  await bothWidths(page, "import-done");

  await expect(todo.getByRole("button", { name: "Resume: qBittorrent" })).toBeVisible();
  await expect(page.getByText("Keys to add again")).toHaveCount(0);

  // Setup neither resumes it nor ticks it.
  await page.goto("/welcome?first=1&step=downloads");
  const row = page.locator(".app", { has: page.getByTestId("tool-qbittorrent") });
  await expect(row).toContainText("Paused");
  await expect(row).toContainText(address);
  await expect(row).toHaveClass(/look/);
  await bothWidths(page, "setup-downloads");
  // On a phone the buttons wrap under the name and stay inside the row.
  await page.setViewportSize({ width: 390, height: 844 });
  const [box, button] = [await row.boundingBox(), await page.getByTestId("tool-qbittorrent-manage").boundingBox()];
  expect(button!.y + button!.height).toBeLessThanOrEqual(box!.y + box!.height);
  await page.getByTestId("tool-qbittorrent-manage").click();
  await expect(page.getByRole("button", { name: "Resume: qBittorrent" })).toBeVisible();
  await bothWidths(page, "setup-manage");
  await page.goto("/welcome?first=1&step=done");
  await expect(page.getByTestId("welcome-done")).toContainText("qBittorrent · Paused");
  await bothWidths(page, "setup-done");
  expect(await state()).toEqual(["admin paused"]);

  // Only the owner's Resume turns it on.
  await page.goto("/welcome?first=1&step=downloads");
  await page.getByTestId("tool-qbittorrent-manage").click();
  await page.getByRole("button", { name: "Resume: qBittorrent" }).click();
  await expect.poll(state).toEqual(["admin working"]);
  await expect(page.getByRole("button", { name: "Resume: qBittorrent" })).toHaveCount(0);

  // Import's own Resume does the same, and the row stays to say so.
  for (const d of await list()) await call("POST", `/downloaders/${d.id}/pause`);
  // One that does not answer offers its settings, not Resume.
  await page.route("**/api/v1/downloaders/*/test", (r) => r.fulfill({ json: { ok: false, text: "refused", health: { state: "paused" } } }));
  await page.goto(donePage);
  await expect(todo.getByRole("link", { name: "Edit qBittorrent" })).toBeVisible();
  await expect(todo.getByRole("button", { name: "Resume: qBittorrent" })).toHaveCount(0);
  await page.unroute("**/api/v1/downloaders/*/test");
  await page.goto(donePage);
  await todo.getByRole("button", { name: "Resume: qBittorrent" }).click();
  await expect(todo.getByRole("status")).toHaveText("Working");
  await expect.poll(state).toEqual(["admin working"]);

  // Leave the server as it was.
  for (const d of await list()) await call("DELETE", `/downloaders/${d.id}`);
  await forget();
});
