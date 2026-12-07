import { test, expect } from "./fixtures.js";
import AxeBuilder from "@axe-core/playwright";
import { activateAndLogin } from "./helpers.js";
const password = "Release-owner-password-2026";
async function register(page, prefix = "/") {
  const email = `release-${Date.now()}@test.invalid`;
  await page.goto(prefix);
  await page
    .getByRole("button", { name: "Create an account", exact: true })
    .click();
  await page.getByLabel("Full name").fill("Release Owner");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await activateAndLogin(page, email, password);
  await expect(
    page.getByRole("heading", { name: "Your connected world" }),
  ).toBeVisible();
}
async function accessible(page) {
  const result = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  expect(
    result.violations.map((v) => ({
      id: v.id,
      impact: v.impact,
      nodes: v.nodes.map((n) => n.target),
    })),
  ).toEqual([]);
}
test("keyboard forms and owner security meet automated accessibility checks", async ({
  page,
}) => {
  await page.goto("/");
  await accessible(page);
  await register(page);
  await accessible(page);
  await page
    .getByRole("button", { name: "Account & security", exact: true })
    .click();
  await expect(
    page.getByText("This session", { exact: false }).first(),
  ).toBeVisible();
  await accessible(page);
});
test("subpath navigation survives reload and browser back; mobile sign-out is visible", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 740 });
  await register(page, "/track");
  await page
    .getByRole("button", { name: "Account & security", exact: true })
    .click();
  await expect(page).toHaveURL(/view=settings/);
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Active sessions" }),
  ).toBeVisible();
  expect(new URL(page.url()).pathname).toBe("/track");
  await page.getByRole("button", { name: "Overview", exact: true }).click();
  await page.goBack();
  await expect(
    page.getByRole("heading", { name: "Active sessions" }),
  ).toBeVisible();
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Welcome back." }),
  ).toBeVisible();
});
test("tile service failure stays bounded and explains the fallback", async ({
  page,
}) => {
  let tileRequests = 0;
  await page.route(/arcgisonline.com|tile.openstreetmap.org/, (route) => {
    tileRequests++;
    return route.abort();
  });
  await register(page);
  await page.getByRole("button", { name: "Live map", exact: true }).click();
  await expect(
    page.getByText(
      "Map tiles are unavailable. Your recorded coordinates remain in device details.",
    ),
  ).toBeVisible();
  await page.waitForTimeout(500);
  expect(tileRequests).toBeLessThan(65);
});
test("administrator inventory and people meet automated accessibility checks", async ({
  page,
}) => {
  await page.route(/arcgisonline.com|tile.openstreetmap.org/, (route) =>
    route.abort(),
  );
  await page.goto("/");
  await page.getByLabel("Email address").fill("admin@test.invalid");
  await page
    .getByLabel("Password", { exact: true })
    .fill("Test-admin-password-2026");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Fleet overview" }),
  ).toBeVisible();
  await accessible(page);
  await page.getByRole("button", { name: "People", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "People & assignments" }),
  ).toBeVisible();
  await accessible(page);
});
