import { test, expect } from "./fixtures.js";
import { inbox } from "./helpers.js";
import AxeBuilder from "@axe-core/playwright";

test("activation, password recovery, and disabled-account protection work end to end", async ({
  page,
  request,
}) => {
  const email = `auth-${Date.now()}@test.invalid`;
  const password = "Original-password-2026";
  const replacement = "Replacement-password-2026";
  await page.goto("/");
  await page
    .getByRole("button", { name: "Create an account", exact: true })
    .click();
  await page.getByLabel("Full name").fill("Authentication Owner");
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Create account", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Activate your account." }),
  ).toBeVisible();
  expect(
    (
      await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
        .analyze()
    ).violations,
  ).toEqual([]);
  const delivered = await inbox(request, email);
  // Email scanners must not activate through GET.
  expect(
    (await request.get(`/activate?token=${delivered.token}`)).status(),
  ).toBe(200);
  expect(
    (
      await request.post("/api/v1/auth/login", { data: { email, password } })
    ).status(),
  ).toBe(403);
  await page.getByLabel("Verification code").fill(delivered.code);
  await page
    .getByRole("button", { name: "Activate account", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Welcome back." }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Forgot password?" }).click();
  await page.getByLabel("Email or recovery phone").fill(email);
  await page.getByRole("button", { name: "Send recovery code" }).click();
  await expect(
    page.getByRole("heading", { name: "Choose a new password." }),
  ).toBeVisible();
  const recovery = await inbox(request, email, "Security: Verification Code");
  await page.getByLabel("Verification code").fill(recovery.code);
  await page.getByLabel("New password").fill(replacement);
  await page.getByRole("button", { name: "Update password" }).click();
  await expect(
    page.getByRole("heading", { name: "Welcome back." }),
  ).toBeVisible();
  expect(
    (
      await request.post("/api/v1/auth/login", { data: { email, password } })
    ).status(),
  ).toBe(401);
  const signedIn = await request.post("/api/v1/auth/login", {
    data: { email, password: replacement },
  });
  expect(signedIn.status()).toBe(200);
  const owner = await signedIn.json();
  const admin = await (
    await request.post("/api/v1/auth/login", {
      data: {
        email: "admin@test.invalid",
        password: "Test-admin-password-2026",
      },
    })
  ).json();
  const headers = { Authorization: `Bearer ${admin.token}` };
  expect(
    (
      await request.put(`/api/v1/admin/users/${owner.user.id}`, {
        headers,
        data: {
          email,
          fullName: "Authentication Owner",
          role: "user",
          isActive: false,
        },
      })
    ).status(),
  ).toBe(200);
  expect(
    (
      await request.get("/api/v1/auth/me", {
        headers: { Authorization: `Bearer ${owner.token}` },
      })
    ).status(),
  ).toBe(401);
  expect(
    (
      await request.post("/api/v1/auth/login", {
        data: { email, password: replacement },
      })
    ).status(),
  ).toBe(403);
  await request.post("/api/v1/auth/resend-activation", { data: { email } });
  expect(
    (
      await request.post("/api/v1/auth/activate", {
        data: { token: delivered.token },
      })
    ).status(),
  ).toBe(401);
});

test("activation email link requires explicit confirmation and cannot be replayed", async ({
  page,
  request,
}) => {
  const email = `link-${Date.now()}@test.invalid`;
  expect(
    (
      await request.post("/api/v1/auth/register", {
        data: { email, password: "Link-password-2026", fullName: "Link Owner" },
      })
    ).status(),
  ).toBe(201);
  const message = await inbox(request, email);
  await page.goto(`/activate?token=${message.token}`);
  await expect(
    page.getByRole("heading", { name: "Activate your account" }),
  ).toBeVisible();
  await page
    .getByRole("button", { name: "Activate account", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Account activated" }),
  ).toBeVisible();
  expect(
    (await request.post(`/activate?token=${message.token}`)).status(),
  ).toBe(401);
});
