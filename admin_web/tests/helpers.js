import { expect } from "@playwright/test";
export async function inbox(request, email, subject = "") {
  let message;
  await expect
    .poll(async () => {
      const response = await request.get(
        `http://127.0.0.1:18081/messages?to=${encodeURIComponent(email)}`,
      );
      const messages = await response.json();
      message = messages
        .filter((item) => item.code && item.subject.includes(subject))
        .at(-1);
      return Boolean(message);
    })
    .toBe(true);
  return message;
}
export async function activateAndLogin(page, email, password) {
  await expect(
    page.getByRole("heading", { name: "Activate your account." }),
  ).toBeVisible();
  const message = await inbox(page.request, email);
  await page.getByLabel("Verification code").fill(message.code);
  await page
    .getByRole("button", { name: "Activate account", exact: true })
    .click();
  await expect(
    page.getByRole("heading", { name: "Welcome back." }),
  ).toBeVisible();
  await page.getByLabel("Email address").fill(email);
  await page.getByLabel("Password", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Sign in", exact: true })
    .first()
    .click();
  await expect(
    page.getByRole("heading", { name: "Your connected world" }),
  ).toBeVisible();
}
