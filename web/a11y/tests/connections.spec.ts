import { expect, test } from "@playwright/test";

import { memberState, origins } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// A calendar connected through the real UI, end to end: the member's Calendars page lists the connectors, the test
// one labeled and the real ones not available here (this run gives the API no OAuth apps); connecting the Test
// calendar goes out through the API's connect flow (OAuth with PKCE against the built-in test provider) and back
// through the app's /connections/callback, landing connected; its Test passes every step and says so to a screen
// reader; and disconnecting it, confirmed, takes it away, ready to connect again.
test.use({ storageState: memberState, viewport: { width: 1280, height: 900 } });

test("a member connects, tests and disconnects the Test calendar", async ({ page }) => {
  await visit(page, `${origins.app}/settings/calendars`);
  const calendars = page.getByRole("list", { name: "Your calendars in Northwind Supply" });
  await expect(calendars).toBeVisible();

  // The test connector, labeled; the real ones listed all the same, not available on this server: why, the settings
  // its operator sets, the guide to setting them up, and Connect there but disabled.
  const connect = calendars.getByRole("button", { name: "Connect Test calendar", exact: true });
  await expect(connect).toBeVisible();
  const testRow = calendars.getByRole("listitem").filter({ hasText: "Test calendar" });
  await expect(testRow.getByText("Test", { exact: true })).toBeVisible();
  for (const [name, setting] of [
    ["Google Calendar", "GOOGLE_OAUTH_CLIENT_ID"],
    ["Microsoft 365 calendar", "MICROSOFT_OAUTH_CLIENT_ID"],
  ]) {
    const row = calendars.getByRole("listitem").filter({ hasText: name });
    await expect(row.getByText("Not available", { exact: true })).toBeVisible();
    await expect(row.getByText(/Not set up on this Harbinger yet/)).toContainText(setting);
    await expect(row.getByRole("link", { name: /How to set it up/ })).toHaveAttribute(
      "href",
      `${origins.docs}/get-started/self-hosting/connectors`,
    );
    const unavailable = row.getByRole("button", { name: `Connect ${name}`, exact: true });
    await expect(unavailable).toBeDisabled();
    await expect(unavailable).toHaveAccessibleDescription(/Not set up on this Harbinger yet/);
  }

  // Connecting: out through the flow and back through the callback, connected.
  const callback = page.waitForRequest((r) => new URL(r.url()).pathname === "/connections/callback");
  await connect.click();
  expect(new URL((await callback).url()).searchParams.get("code"), "the provider's code, sent back").toBeTruthy();
  await page.waitForURL(`${origins.app}/settings/calendars`);
  await expect(page.getByRole("status").filter({ hasText: "Connected" })).toContainText("test.person@example.com");
  const connection = calendars.getByRole("listitem").filter({ hasText: "test.person@example.com" });
  await expect(connection.getByText("Working", { exact: true })).toBeVisible();
  await expect(connection.getByText("Test", { exact: true }).first(), "the Test badge").toBeVisible();
  await expect(connection.getByText(/Test data/)).toBeVisible();
  await expect(calendars.getByRole("button", { name: "Connect Test calendar", exact: true })).toHaveCount(0);

  // Testing it: every step passes, and the result is said in a live region.
  await connection.getByRole("button", { name: "Test Test calendar", exact: true }).click();
  const steps = connection.getByRole("list", { name: "Test calendar's test" });
  await expect(steps).toBeVisible();
  const items = steps.getByRole("listitem");
  await expect(items).toHaveCount(6);
  for (const item of await items.all()) {
    await expect(item).toContainText(/^Passed: /);
  }
  await expect(connection.getByText("Test passed", { exact: true })).toBeVisible();
  await expect(connection.getByRole("status")).toHaveText(/every check passed/);

  // Disconnecting, asked first: gone, and the Test calendar is there to connect again.
  await connection.getByRole("button", { name: "Disconnect Test calendar", exact: true }).click();
  const dialog = page.getByRole("alertdialog", { name: "Disconnect Test calendar?" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Disconnect", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(calendars.getByRole("listitem").filter({ hasText: "test.person@example.com" })).toHaveCount(0);
  await expect(calendars.getByRole("button", { name: "Connect Test calendar", exact: true })).toBeVisible();
});
