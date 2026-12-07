import AxeBuilder from "@axe-core/playwright";
import { test, expect } from "./fixtures.js";
import { inbox, activateAndLogin } from "./helpers.js";
const password = "Owner-password-2026";
async function account(request, email) {
  const response = await request.post("/api/v1/auth/register", {
    data: { email, password, fullName: "Test Owner" },
  });
  expect(response.status()).toBe(201);
  const message = await inbox(request, email);
  const activation = await request.post("/api/v1/auth/activate", {
    data: { email, code: message.code },
  });
  expect(activation.status()).toBe(200);
  const login = await request.post("/api/v1/auth/login", {
    data: { email, password },
  });
  expect(login.status()).toBe(200);
  return login.json();
}
async function enroll(request, suffix) {
  const login = await request.post("/api/v1/auth/login", {
    data: { email: "admin@test.invalid", password: "Test-admin-password-2026" },
  });
  expect(login.status()).toBe(200);
  const admin = await login.json();
  const response = await request.post("/api/v1/admin/devices", {
    headers: { Authorization: `Bearer ${admin.token}` },
    data: {
      deviceUuid: `TRACKER-${suffix}`,
      serialNumber: `SN-${suffix}`,
      name: "Travel laptop",
      laptopModel: "ThinkPad X390",
    },
  });
  expect(response.status()).toBe(201);
  return response.json();
}
test("owner connects a device, sees real telemetry, transfers it, and loses access", async ({
  page,
  request,
}) => {
  const suffix = Date.now().toString();
  const email = `owner-${suffix}@test.invalid`;
  const { device, secret, pairingCode } = await enroll(request, suffix);
  await page.goto("/");
  await page
    .getByRole("button", { name: "Create an account", exact: true })
    .click();
  await page.getByLabel("Full name").fill("Test Owner");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await activateAndLogin(page, email, password);
  await expect(
    page.getByRole("heading", { name: "Your connected world" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Connect a device", exact: true })
    .click();
  await page.getByLabel("Device identifier").fill(device.deviceUuid);
  await page.getByLabel("Pairing code", { exact: true }).fill(pairingCode);
  await page
    .getByRole("button", { name: "Connect device", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Travel laptop", exact: true }),
  ).toBeVisible();
  await expect(page.getByText("Waiting for a GPS fix")).toBeVisible();
  const ingest = await request.post("/api/v1/telemetry/ingest", {
    data: {
      deviceId: device.deviceUuid,
      secret,
      latitude: -1.286389,
      longitude: 36.817223,
      battery: 0,
      signal: -70,
      speed: 12,
      heading: 90,
      timestamp: 0,
    },
  });
  expect(ingest.status()).toBe(200);
  await expect(
    page.getByText("-1.28639, 36.81722", { exact: true }),
  ).toBeVisible();
  await expect(page.getByText("0%", { exact: true }).first()).toBeVisible();
  await page
    .getByRole("button", { name: "Location history", exact: true })
    .click();
  await page.getByRole("button", { name: "Last 24h", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "Play journey", exact: true }),
  ).toBeVisible();
  const historyA11y = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  expect(
    historyA11y.violations.map((v) => ({
      id: v.id,
      nodes: v.nodes.map((n) => n.target),
    })),
  ).toEqual([]);
  await page.getByRole("button", { name: "Overview", exact: true }).click();
  await page
    .getByRole("button", { name: "Transfer device", exact: true })
    .click();
  const code = await page.locator(".credential code").innerText();
  const next = await account(request, `next-${suffix}@test.invalid`);
  const claimed = await request.post("/api/v1/trackers/claim", {
    headers: { Authorization: `Bearer ${next.token}` },
    data: { token: code },
  });
  expect(claimed.status()).toBe(200);
  await page.getByRole("button", { name: "Close dialog" }).click();
  await expect(
    page.getByRole("heading", { name: "Your first connection starts here" }),
  ).toBeVisible();
  await page.screenshot({
    path: "test-results/owner-empty.png",
    fullPage: true,
  });
  const denied = await request.get("/api/v1/users", {
    headers: { Authorization: `Bearer ${next.token}` },
  });
  expect(denied.status()).toBe(403);
});
test("owner UI fits a narrow screen and can sign out", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await page
    .getByRole("button", { name: "Create an account", exact: true })
    .click();
  await page.getByLabel("Full name").fill("Mobile Owner");
  const email = `mobile-${Date.now()}@test.invalid`;
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await activateAndLogin(page, email, password);
  await expect(
    page.getByRole("heading", { name: "Your connected world" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page
    .getByRole("button", { name: "Account & security", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Active sessions" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Revoke", exact: true })
    .first()
    .click();
  await expect(
    page.getByRole("heading", { name: "Welcome back." }),
  ).toBeVisible();
  await page.screenshot({
    path: "test-results/mobile-login.png",
    fullPage: true,
  });
});
test("admin inventory and pairing remain available", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("Email address").fill("admin@test.invalid");
  await page
    .getByLabel("Password", { exact: true })
    .fill("Test-admin-password-2026");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Fleet overview" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "People", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "People & assignments" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Overview", exact: true }).click();
  await page.screenshot({
    path: "test-results/admin-overview.png",
    fullPage: true,
  });
});
