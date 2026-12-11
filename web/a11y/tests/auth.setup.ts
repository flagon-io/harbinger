import { mkdirSync, writeFileSync } from "node:fs";
import { dirname } from "node:path";

import { expect, type Page, test as setup } from "@playwright/test";

import { developerWorkspace, workspace } from "../lib/pages.ts";
import { developerState, invitationFile, inviteeState, memberState, origins, severalState } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// The member, the invitee, the developer and the one in several workspaces each sign in once, through the sign-in form
// as anyone would, and every signed-in page reuses the session the API gave them: signing in for each would soon meet
// the API's limit on passwords tried for one address. The member is the seeded owner of Northwind Supply, the invitee
// the seeded account new to Harbinger (internal/seed), both seeded into the run's own database, made empty as it
// started (playwright.config.ts): nothing is left from an earlier run, so the token, the team, the records, the
// catalog item, the resource and its booking, the customer and its job, and the invitation below are always made,
// never looked for.
export const member = { email: "sam@harbinger.test", password: "sam-seeded-harbinger" };
const invitee = { email: "riley@harbinger.test", name: "Riley Chen", password: "riley-seeded-harbinger" };
// The developer is the seeded owner of Kestrel Labs, which made the seeded app Form Relay: its own page is theirs.
const developer = { email: "drew@harbinger.test", password: "drew-seeded-harbinger" };
// In two workspaces, Bluebird Services' owner and Northwind Supply's admin: signing in, they choose one.
const several = { email: "casey@harbinger.test", password: "casey-seeded-harbinger" };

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
  // Sales is the Pipeline app, which the seed installs on the member's workspace (seed.Installs).
  await visit(page, `${origins.app}/${workspace}/sales`);
  await page.getByRole("button", { name: "Set up a pipeline" }).click();
  await page.waitForURL(/\/sales\?pipeline=/);
  await visit(page, `${origins.app}/${workspace}/sales/deals/new?customer=${customer}`);
  await page.getByLabel("Name", { exact: true }).fill("Accessibility review");
  await page.getByRole("button", { name: "Add deal" }).click();
  await page.waitForURL(/\/sales\/deals\/[a-z]+_[0-9a-z]{26}$/);
  // So does a catalog item's: added through the New item dialog, which goes on to its page. It's a service, which the
  // agreement below provides.
  await visit(page, `${origins.app}/${workspace}/catalog`);
  await page.getByRole("button", { name: "New item" }).click();
  const newItem = page.getByRole("dialog", { name: "New item" });
  await newItem.getByLabel("Name").fill("Accessibility audit");
  await newItem.getByLabel("Price", { exact: true }).fill("125");
  await newItem.getByRole("button", { name: "Add item" }).click();
  await page.waitForURL((url) => /^\/[^/]+\/catalog\/item_[0-9a-z]{26}$/.test(url.pathname));

  // And a resource's: added through the Add resource dialog, which goes on to its page. Then a booking of it, through
  // the board's Book time dialog, so the board has a row and a block to show.
  await visit(page, `${origins.app}/${workspace}/schedule/resources`);
  await page.getByRole("button", { name: "Add resource" }).click();
  const newResource = page.getByRole("dialog", { name: "Add resource" });
  await newResource.getByLabel("Name").fill("Service van");
  await newResource.getByRole("button", { name: "Add resource" }).click();
  await page.waitForURL((url) => /^\/[^/]+\/schedule\/resources\/resource_[0-9a-z]{26}$/.test(url.pathname));
  await visit(page, `${origins.app}/${workspace}/schedule`);
  await page.getByRole("button", { name: "Book time" }).click();
  const bookTime = page.getByRole("dialog", { name: "Book time" });
  await bookTime.getByLabel("Title").fill("Accessibility review");
  await bookTime.getByRole("button", { name: "Book", exact: true }).click();
  await expect(bookTime).toBeHidden();

  // A job's page needs a job, and an agreement's an agreement, and each a customer with a place, which the app has no
  // pages to add yet: those are made through the API, with the member's own session, as the Customers app would. Then
  // the agreement, through its form, for that customer at that place providing the catalog's service, which starts it
  // tomorrow, weekly, in the browser's zone, then goes on to its page. Then the job, through the New job dialog, which
  // goes on to its page; it waits for a visit, on the dispatch board.
  const session = (await context.cookies()).find((c) => c.name === "__Host-session")?.value;
  expect(session, "the member has no session").toBeTruthy();
  const asMember = async <T>(method: string, path: string, data?: unknown): Promise<T> => {
    const res = await context.request.fetch(origins.api + path, {
      method,
      headers: { Authorization: `Bearer ${session}`, Accept: "application/json" },
      ...(data === undefined ? {} : { data }),
    });
    expect(res.ok(), `${method} ${path} answered ${res.status()}`).toBe(true);
    return (await res.json()) as T;
  };
  const workspaces = await asMember<{ id: string; slug: string }[]>("GET", "/workspaces");
  const workspaceId = workspaces.find((w) => w.slug === workspace)?.id;
  expect(workspaceId, "the member's workspace isn't theirs").toBeTruthy();
  const contact = await asMember<{ id: string }>("POST", `/workspaces/${workspaceId}/contacts`, {
    kind: "organization",
    name: "Accessibility Partners",
  });
  const placed = await asMember<{ id: string }>("POST", `/workspaces/${workspaceId}/customers`, {
    contact_id: contact.id,
  });
  await asMember("POST", `/workspaces/${workspaceId}/customers/${placed.id}/places`, {
    label: "Main office",
    address: { country: "US", lines: ["1 Example Way"], locality: "Wilmington", region: "DE", postal_code: "19801" },
  });
  // An invoice's page needs an invoice: a draft for the customer, a line written in, made through the API as the
  // place above is; the invoices list links to it.
  await asMember("POST", `/workspaces/${workspaceId}/invoices`, {
    customer_id: placed.id,
    currency: "USD",
    lines: [
      {
        description: "Accessibility review",
        quantity: { value: "1", unit: "each" },
        unit_price: { amount: "12500", currency: "USD", per: "each" },
      },
    ],
  });
  await visit(page, `${origins.app}/${workspace}/agreements/new`);
  await page.getByLabel("Customer", { exact: true }).selectOption({ label: "Accessibility Partners" });
  await expect(page.getByLabel("Place", { exact: true })).toBeEnabled();
  await page.getByLabel("Service", { exact: true }).selectOption({ label: "Accessibility audit" });
  await page.getByLabel("Visit length, in minutes").fill("45");
  await page.getByLabel("Amount").fill("45");
  await page.getByRole("button", { name: "Add agreement" }).click();
  await page.waitForURL(/\/agreements\/agreement_[0-9a-z]{26}$/);
  // Jobs are the Field service app's, which the owner installs from its page in the marketplace, as they would.
  await visit(page, `${origins.app}/${workspace}/apps/field-service`);
  await page.getByRole("button", { name: "Install Field service" }).click();
  await page
    .getByRole("alertdialog", { name: "Install Field service?" })
    .getByRole("button", { name: "Install" })
    .click();
  await expect(page.getByRole("button", { name: "Install Field service" })).toBeHidden();
  await visit(page, `${origins.app}/${workspace}/jobs`);
  await page.getByRole("button", { name: "New job" }).click();
  const newJob = page.getByRole("dialog", { name: "New job" });
  await newJob.getByLabel("Customer").selectOption({ label: "Accessibility Partners" });
  await expect(newJob.getByLabel("Place")).toBeEnabled();
  await newJob.getByLabel("Summary").fill("Accessibility review");
  await newJob.getByRole("button", { name: "Add job" }).click();
  await page.waitForURL((url) => /^\/[^/]+\/jobs\/job_[0-9a-z]{26}$/.test(url.pathname));
  // Its files list one: a photo started through the API, as the page's Take a photo would, waiting for its bytes,
  // which the run's store never takes (playwright.config.ts). The customer's files stay empty.
  const jobId = new URL(page.url()).pathname.split("/").pop();
  await asMember("POST", `/workspaces/${workspaceId}/objects/fieldservice.job/records/${jobId}/attachments`, {
    name: "Before the work.jpg",
    content_type: "image/jpeg",
    size: 2048,
  });

  // A quote's pages need a quote: Quotes installed from its page in the marketplace, as for Field service, then a draft
  // for the customer with a place, at that place, offering the catalog item made above, made through the API with the
  // member's session, as the New quote form would make it. It stays a draft, so its form can be scanned too.
  await visit(page, `${origins.app}/${workspace}/apps/quotes`);
  await page.getByRole("button", { name: "Install Quotes" }).click();
  await page.getByRole("alertdialog", { name: "Install Quotes?" }).getByRole("button", { name: "Install" }).click();
  await expect(page.getByRole("button", { name: "Install Quotes" })).toBeHidden();
  const [audit] = await asMember<{ id: string }[]>("GET", `/workspaces/${workspaceId}/catalog-items?active=true`);
  const [office] = await asMember<{ id: string }[]>("GET", `/workspaces/${workspaceId}/customers/${placed.id}/places`);
  expect(audit, "the catalog item made above isn't there").toBeTruthy();
  await asMember("POST", `/workspaces/${workspaceId}/quotes`, {
    title: "Accessibility review",
    customer_id: placed.id,
    place_id: office.id,
    lines: [{ item_id: audit.id, quantity: "1" }],
  });

  // An application record's pages need a record, and a record a jurisdiction and a regulated product, which a
  // technician records at a stop: made through the API, as the form on My day would send them.
  const jurisdictions = await asMember<{ code: string }[]>("GET", `/workspaces/${workspaceId}/jurisdictions`);
  if (!jurisdictions.some((j) => j.code === "US-DE")) {
    await asMember("POST", `/workspaces/${workspaceId}/jurisdictions`, {
      code: "US-DE",
      name: "Delaware",
      required_fields: ["product.registration_number", "applicator.license_number"],
      retention_years: 3,
    });
  }
  const product = await asMember<{ id: string }>("POST", `/workspaces/${workspaceId}/catalog-items`, {
    kind: "product",
    name: "Sample concentrate",
    unit_price: { amount: "4500", currency: "USD", per: "each" },
    registration_number: "12345-678",
    active_ingredient: "Ingredient A 7.9%",
  });
  const now = new Date().toISOString();
  await asMember("POST", `/workspaces/${workspaceId}/application-records`, {
    jurisdiction: "US-DE",
    product: { item_id: product.id, name: "Sample concentrate", registration_number: "12345-678" },
    amount: { value: "1.5", unit: "fl oz" },
    location: "Back perimeter",
    applied_at: now,
    zone: "America/New_York",
    applicator: { name: "Accessibility reviewer", license_number: "DE-00000" },
    customer: { name: "Accessibility Partners" },
    recorded: { at: now },
  });

  // A territory's page needs a territory, and a route plan's a plan: the member adds one of each through the API, as
  // the pages would: a territory they work, drawn and with a depot, and today's plan for it (in UTC, the zone the scan
  // visits the plans in), a preview, so its page offers Apply.
  const me = await asMember<{ id: string }>("GET", "/users/me");
  const territory = await asMember<{ id: string }>("POST", `/workspaces/${workspaceId}/territories`, {
    name: "Accessibility North",
    color: "#2563eb",
    postal_codes: ["19801"],
    area: {
      type: "Polygon",
      coordinates: [
        [
          [-75.6, 39.7],
          [-75.5, 39.7],
          [-75.5, 39.8],
          [-75.6, 39.8],
          [-75.6, 39.7],
        ],
      ],
    },
    route_days: [1, 2, 3, 4, 5, 6, 7],
    technician_ids: [me.id],
    depot: { longitude: -75.55, latitude: 39.74 },
  });
  await asMember("POST", `/workspaces/${workspaceId}/route-plans`, {
    day: new Date().toISOString().slice(0, 10),
    zone: "UTC",
    territory_id: territory.id,
    apply: false,
  });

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

  // In several workspaces, signing in lands on choosing one, never whichever happens to come first.
  const choosers = await browser.newContext();
  const choosing = await choosers.newPage();
  await signIn(choosing, several);
  await expect(choosing).toHaveURL(`${origins.app}/workspaces`);
  await expect(choosing.getByRole("heading", { level: 1 })).toHaveText("Choose a workspace");
  await choosers.storageState({ path: severalState });
  await choosers.close();
});
