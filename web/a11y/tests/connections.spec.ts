import { expect, test } from "@playwright/test";

import { memberState, origins } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// A calendar linked through the real UI, end to end: the member's Connected accounts page has a section for each
// workspace, each with its own "Link an account", which lists the connectors a member may link: the test one labeled,
// and the real ones not available here (this run gives the API no OAuth apps). Linking the Test calendar goes out
// through the API's connect flow (OAuth with PKCE against the built-in test provider) and back through the app's
// /connections/callback, landing linked; its Test passes every step and says so to a screen reader; and removing it,
// confirmed, takes it away, ready to link again.
test.use({ storageState: memberState, viewport: { width: 1280, height: 900 } });

const WORKSPACE = "Northwind Supply";

test("a member links, tests and removes the Test calendar", async ({ page }) => {
  await visit(page, `${origins.app}/settings/connected-accounts`);
  await expect(page.getByRole("heading", { name: "Connected accounts", level: 1 })).toBeVisible();
  const toLink = page.getByRole("list", { name: `Link an account, Calendars: Your accounts in ${WORKSPACE}` });
  await expect(toLink).toBeVisible();
  // Nothing linked yet: no list of linked accounts, only what can be linked.
  await expect(page.getByRole("list", { name: `Your accounts in ${WORKSPACE}`, exact: true })).toHaveCount(0);

  // The test connector, labeled; the real ones listed all the same, not available on this server: why, never the
  // settings its operator sets (those are the operator's), the guide to setting them up, and Link there but disabled. Only what a member may link is
  // here: the workspace's contacts are its integrations, not anyone's own.
  const link = toLink.getByRole("button", { name: "Link Test calendar", exact: true });
  await expect(link).toBeVisible();
  const testRow = toLink.getByRole("listitem").filter({ hasText: "Test calendar" });
  await expect(testRow.getByText("Test", { exact: true })).toBeVisible();
  await expect(toLink.getByRole("listitem").filter({ hasText: "Test contacts" })).toHaveCount(0);
  for (const name of ["Google Calendar", "Microsoft 365 calendar"]) {
    const row = toLink.getByRole("listitem").filter({ hasText: name });
    await expect(row.getByText("Not available", { exact: true })).toBeVisible();
    await expect(row.getByText(/Not set up on this Harbinger yet/)).toContainText("Whoever runs this server");
    await expect(row).not.toContainText(/_OAUTH_CLIENT_/);
    await expect(row.getByRole("link", { name: /How to set it up/ })).toHaveAttribute(
      "href",
      `${origins.docs}/get-started/self-hosting/connectors`,
    );
    const unavailable = row.getByRole("button", { name: `Link ${name}`, exact: true });
    await expect(unavailable).toBeDisabled();
    await expect(unavailable).toHaveAccessibleDescription(/Not set up on this Harbinger yet/);
  }

  // Linking: out through the flow and back through the callback, linked.
  const callback = page.waitForRequest((r) => new URL(r.url()).pathname === "/connections/callback");
  await link.click();
  expect(new URL((await callback).url()).searchParams.get("code"), "the provider's code, sent back").toBeTruthy();
  await page.waitForURL(`${origins.app}/settings/connected-accounts`);
  await expect(page.getByRole("status").filter({ hasText: "Connected" })).toContainText("test.person@example.com");
  const linked = page.getByRole("list", { name: `Your accounts in ${WORKSPACE}`, exact: true });
  const connection = linked.getByRole("listitem").filter({ hasText: "test.person@example.com" });
  await expect(connection.getByText("Working", { exact: true })).toBeVisible();
  await expect(connection.getByText("Test", { exact: true }).first(), "the Test badge").toBeVisible();
  await expect(connection.getByText(/Test data/)).toBeVisible();
  await expect(page.getByRole("button", { name: "Link Test calendar", exact: true })).toHaveCount(0);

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

  // Removing it, asked first: gone, and the Test calendar is there to link again.
  await connection.getByRole("button", { name: "Disconnect Test calendar", exact: true }).click();
  const dialog = page.getByRole("alertdialog", { name: "Disconnect Test calendar?" });
  await expect(dialog).toBeVisible();
  await dialog.getByRole("button", { name: "Disconnect", exact: true }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByRole("listitem").filter({ hasText: "test.person@example.com" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Link Test calendar", exact: true })).toBeVisible();
});
