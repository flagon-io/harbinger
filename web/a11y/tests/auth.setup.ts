import { expect, test as setup } from "@playwright/test";

import { workspace } from "../lib/pages.ts";
import { memberState, origins } from "../lib/servers.ts";

// The member signs in once, through the sign-in form as anyone would, and every signed-in page reuses the session the
// API gave them: signing in for each would soon meet the API's limit on passwords tried for one address. They're the
// seeded owner of Northwind Supply (internal/seed), put back as written before the API started.
export const member = { email: "sam@harbinger.test", password: "sam-seeded-harbinger" };

setup("the member signs in, and has a token to show", async ({ page }) => {
  await page.goto(`${origins.www}/login`);
  await page.getByLabel("Email address").fill(member.email);
  await page.getByLabel("Password", { exact: true }).fill(member.password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL(`${origins.www}/${workspace}`);

  // A token's own page needs a token: made through the form, as they'd make one, unless an earlier run left one.
  const tokens = page.locator('main a[href^="/settings/tokens/"]:not([href="/settings/tokens/new"])');
  await page.goto(`${origins.www}/settings/tokens`);
  await expect(page.getByRole("heading", { name: "Your tokens" })).toBeVisible();
  if ((await tokens.count()) === 0) {
    await page.goto(`${origins.www}/settings/tokens/new`);
    await page.getByLabel("Name").fill("Accessibility checks");
    await page.getByRole("checkbox", { name: /user:read/ }).check();
    await page.getByRole("button", { name: "Generate token" }).click();
    await expect(page.getByText("Accessibility checks", { exact: false }).first()).toBeVisible();
    await expect(page.getByRole("button", { name: "Generate token" })).toBeHidden();
    await page.goto(`${origins.www}/settings/tokens`);
    await expect(tokens.first()).toBeVisible();
  }

  await page.context().storageState({ path: memberState });
});
