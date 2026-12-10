import { mkdirSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";

import { expect, type Page, test as setup } from "@playwright/test";

import { developerWorkspace, workspace } from "../lib/pages.ts";
import { developerState, invitationFile, inviteeState, memberState, origins } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// The member, the invitee and the developer each sign in once, through the sign-in form as anyone would, and every signed-in page
// reuses the session the API gave them: signing in for each would soon meet the API's limit on passwords tried for one
// address. The member is the seeded owner of Northwind Supply, the invitee the seeded account new to Harbinger
// (internal/seed), both seeded into the run's own database, made empty as it started (playwright.config.ts): nothing
// is left from an earlier run, so the token, the team, the records and the invitation below are always made, never
// looked for.
export const member = { email: "sam@harbinger.test", password: "sam-seeded-harbinger" };
const invitee = { email: "riley@harbinger.test", name: "Riley Chen", password: "riley-seeded-harbinger" };
// The developer is the seeded owner of Kestrel Labs, which made the seeded app Form Relay: its own page is theirs.
const developer = { email: "drew@harbinger.test", password: "drew-seeded-harbinger" };

async function signIn(page: Page, who: { email: string; password: string }) {
  await visit(page, `${origins.app}/login`);
  await page.getByLabel("Email address").fill(who.email);
  await page.getByLabel("Password", { exact: true }).fill(who.password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL((url) => url.pathname !== "/login");
}

setup("the member signs in, has things to show, and invites the invitee, who signs in too", async ({ browser }) => {
  const context = await browser.newContext();
  const page = await context.newPage();
  await signIn(page, member);
  await expect(page).toHaveURL(`${origins.app}/${workspace}`);

  // A token's own page needs a token: made through the form, as they'd make one.
  await visit(page, `${origins.app}/settings/tokens/new`);
  await page.getByLabel("Name").fill("Accessibility checks");
  await page.getByRole("checkbox", { name: /user:read/ }).check();
  await page.getByRole("button", { name: "Generate token" }).click();
  await expect(page.getByText("Accessibility checks", { exact: false }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Generate token" })).toBeHidden();

  // So does a workspace token's: made through the workspace's form, by its owner.
  await visit(page, `${origins.app}/${workspace}/settings/access-tokens/new`);
  await page.getByLabel("Name").fill("Accessibility checks");
  await page.getByRole("checkbox", { name: /members:read/ }).check();
  await page.getByRole("button", { name: "Generate token" }).click();
  await expect(page.getByText("Accessibility checks", { exact: false }).first()).toBeVisible();
  await expect(page.getByRole("button", { name: "Generate token" })).toBeHidden();

  // A team's page needs a team: made through the New team dialog, which goes on to its page.
  await visit(page, `${origins.app}/${workspace}/teams`);
  await page.getByRole("button", { name: "New team" }).click();
  const newTeam = page.getByRole("dialog", { name: "New team" });
  await newTeam.getByLabel("Name").fill("Accessibility");
  await newTeam.getByRole("button", { name: "Create team" }).click();
  await page.waitForURL(`${origins.app}/${workspace}/teams/accessibility`);

  // A contact's, a customer's and a deal's pages need one each: an organization added through the form, made a
  // customer from its page, and a deal for it on the pipeline the member sets up once Sales is installed.
  await visit(page, `${origins.app}/${workspace}/contacts/new`);
  await page.getByRole("radio", { name: "An organization" }).click();
  await page.getByLabel("Name", { exact: true }).fill("Accessibility Works");
  await page.getByRole("button", { name: "Add contact" }).click();
  await page.waitForURL(/\/contacts\/[a-z]+_[0-9a-z]{26}$/);
  await page.getByRole("button", { name: "Make a customer" }).first().click();
  await page.waitForURL(/\/customers\/[a-z]+_[0-9a-z]{26}$/);
  const customer = new URL(page.url()).pathname.split("/").at(-1)!;
  // Sales is the Pipeline app, which nothing seeds: the member installs it from Add apps, as an owner would.
  await visit(page, `${origins.app}/${workspace}/apps/pipeline`);
  await page.getByRole("button", { name: "Install Pipeline" }).click();
  await page.getByRole("button", { name: "Install", exact: true }).click();
  await expect(page.getByText("Pipeline installed")).toBeVisible();
  await visit(page, `${origins.app}/${workspace}/sales`);
  await page.getByRole("button", { name: "Set up a pipeline" }).click();
  await page.waitForURL(/\/sales\?pipeline=/);
  await visit(page, `${origins.app}/${workspace}/sales/deals/new?customer=${customer}`);
  await page.getByLabel("Name", { exact: true }).fill("Accessibility review");
  await page.getByRole("button", { name: "Add deal" }).click();
  await page.waitForURL(/\/sales\/deals\/[a-z]+_[0-9a-z]{26}$/);

  // An invitation's page needs an invitation: the member sends the invitee one through the dialog. The list names it
  // by the address, or by the invitee's name, as they have an account; its ID is the row's title's.
  await visit(page, `${origins.app}/${workspace}/members/invitations`);
  const dialog = page.getByRole("dialog", { name: "Invite someone" });
  await page.getByRole("button", { name: "Invite someone" }).click();
  await dialog.getByLabel("Email").fill(invitee.email);
  await dialog.getByRole("button", { name: "Send invitation" }).click();
  await expect(dialog).toBeHidden();
  await visit(page, `${origins.app}/${workspace}/members/invitations`);
  const invited = page
    .locator('span[id^="invitation-"]')
    .filter({ hasText: new RegExp(`${invitee.email}|${invitee.name}`) });
  await expect(invited).toHaveCount(1);
  const id = (await invited.getAttribute("id"))?.replace(/^invitation-/, "");
  expect(id, "the invitation's row has no ID").toMatch(/^invite_[0-7][0-9a-hjkmnp-tv-z]{25}$/);
  mkdirSync(dirname(invitationFile), { recursive: true });
  writeFileSync(invitationFile, JSON.stringify({ id }));
  await context.storageState({ path: memberState });
  await context.close();

  const theirs = await browser.newContext();
  await signIn(await theirs.newPage(), invitee);
  await theirs.storageState({ path: inviteeState });
  await theirs.close();

  const developers = await browser.newContext();
  const theirPage = await developers.newPage();
  await signIn(theirPage, developer);
  await expect(theirPage).toHaveURL(`${origins.app}/${developerWorkspace}`);
  await developers.storageState({ path: developerState });
  await developers.close();
});
