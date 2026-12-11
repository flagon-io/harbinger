import { expect, type Locator, type Page, test } from "@playwright/test";

import { Keyboard, focused } from "../lib/keyboard.ts";
import { workspace } from "../lib/pages.ts";
import { inviteeState, memberState, origins, severalState } from "../lib/servers.ts";
import { visit } from "../lib/streamed.ts";

// The paths someone takes without a mouse, on a desktop's width: the skip link, the site's header signed out and in,
// a docs page's actions and credits, search, signing in, dialogs, the account menu and a workspace's sidebar. Every step checks that
// what focus left showed it had it. On a phone's width, the header's controls are checked for a finger instead.
test.use({ viewport: { width: 1280, height: 800 }, reducedMotion: "reduce" });

const named = (name: string | RegExp) => (f: { name: string }) =>
  typeof name === "string" ? f.name === name : name.test(f.name);

// Exactly one account menu on the page, in its header at the top right, and none in a sidebar or its sheet: the one
// place it has on every signed-in page. Returns its button.
async function expectOneAccountMenu(page: Page, width: number): Promise<Locator> {
  const account = page.getByRole("button", { name: "Your account", exact: true }).filter({ visible: true });
  await expect(account).toHaveCount(1);
  await expect(
    page.locator("header").getByRole("button", { name: "Your account" }).filter({ visible: true }),
  ).toHaveCount(1);
  await expect(
    page.locator("[data-slot=sidebar] [data-account-menu], [data-sidebar=sidebar] [data-account-menu]"),
  ).toHaveCount(0);
  const box = await account.boundingBox();
  expect(box, "the account menu is drawn").not.toBeNull();
  expect(box?.y ?? Infinity, "at the top").toBeLessThan(80);
  expect(width - ((box?.x ?? 0) + (box?.width ?? 0)), "at the right").toBeLessThan(40);
  return account;
}

test.describe("signed out", () => {
  for (const [app, path] of [
    ["www", "/"],
    ["docs", "/"],
  ] as const) {
    test(`the skip link comes first on ${app}, shows, and skips to the content`, async ({ page }) => {
      await visit(page, origins[app] + path);
      const keys = new Keyboard(page);
      expect((await keys.press("Tab"))?.name).toBe("Skip to content");
      const link = page.getByRole("link", { name: "Skip to content" });
      await expect(link).toBeInViewport();
      expect((await link.boundingBox())?.width ?? 0).toBeGreaterThan(40);
      await page.keyboard.press("Enter");
      await expect(page).toHaveURL(/#content$/);
      await keys.press("Tab");
      expect(await page.evaluate(() => document.getElementById("content")?.contains(document.activeElement))).toBe(
        true,
      );
    });
  }

  test("the site's header, in order, each showing focus", async ({ page }) => {
    await visit(page, `${origins.www}/pricing`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Sign up"));
    const names = seen.map((f) => f.name);
    expect(names[0]).toBe("Skip to content");
    expect(names[1], "the wordmark, home, has a name").toBeTruthy();
    const order = ["Product", "Pricing", "Docs", "Sign in", "Sign up"];
    expect(names.filter((n) => order.includes(n))).toEqual(order);
    // The theme, after signing up.
    const theme = await keys.press("Tab");
    expect(theme?.name).toMatch(/theme/i);
    await keys.checkCurrent();
  });

  // The page you're on is said, not only shown: its link alone is aria-current="page", and the docs, another site,
  // never are.
  test("the site's header marks the page you're on, and only it", async ({ page }) => {
    await visit(page, `${origins.www}/pricing`);
    const nav = page.getByRole("navigation", { name: "Main" });
    await expect(nav.getByRole("link", { name: "Pricing" })).toHaveAttribute("aria-current", "page");
    await expect(nav.locator("[aria-current]")).toHaveCount(1);
    await expect(nav.getByRole("link", { name: "Docs" })).not.toHaveAttribute("aria-current");
  });

  // The docs' header ends as www's does (HeaderActions): its own link, then signing in and up on the app, then the theme.
  test("the docs' header ends as the site's does, in order, each showing focus", async ({ page }) => {
    await visit(page, `${origins.docs}/`);
    const keys = new Keyboard(page);
    const names = (await keys.tabTo(named("Sign up"))).map((f) => f.name);
    const order = ["API reference", "Sign in", "Sign up"];
    expect(names.filter((n) => order.includes(n))).toEqual(order);
    expect((await keys.press("Tab"))?.name).toMatch(/theme/i);
    await keys.checkCurrent();
    expect(await page.getByRole("link", { name: "Sign up" }).getAttribute("href")).toBe(`${origins.app}/signup`);
  });

  // The footer's social row: a network that's on is a link, in the tab order, showing focus; one that's off shows,
  // dimmed, as an image named coming soon, and is never focused.
  test("the footer's social row tabs only to the networks that are on", async ({ page }) => {
    await visit(page, `${origins.www}/pricing`);
    const footer = page.locator("footer");
    const row = footer.getByRole("list").filter({ has: page.getByRole("img", { name: /coming soon$/ }) });
    const links = row.getByRole("link");
    const soon = row.getByRole("img", { name: /^Harbinger on .+, coming soon$/ });
    const on = [
      "Harbinger on Discord (opens in a new tab)",
      "Harbinger on GitHub (opens in a new tab)",
      "Flagon on LinkedIn (opens in a new tab)",
    ];
    await expect(links).toHaveCount(on.length);
    for (const [i, name] of on.entries()) await expect(links.nth(i)).toHaveAccessibleName(name);
    expect(await soon.count()).toBeGreaterThan(0);
    for (const span of await soon.all()) {
      expect(await span.evaluate((el) => el.tagName)).toBe("SPAN");
      expect(await span.evaluate((el) => (el as HTMLElement).tabIndex)).toBe(-1);
    }
    // Through the page to the chat's logo, then the repository's and LinkedIn's, then straight on to the footer's first column: none of
    // the coming-soon logos between.
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named(on[0]), 200);
    expect(seen.filter((f) => f.name.startsWith("Harbinger on")).length).toBe(1);
    expect((await keys.press("Tab"))?.name).toBe(on[1]);
    expect((await keys.press("Tab"))?.name).toBe(on[2]);
    expect((await keys.press("Tab"))?.name).toBe("Apps");
  });

  // Below lg the header keeps the logo, its one button and the menu: each a finger's 44 pixels, at least, each way.
  test.describe("on a phone", () => {
    test.use({ viewport: { width: 390, height: 844 } });

    test("the site's header's controls are big enough to tap", async ({ page }) => {
      await visit(page, `${origins.www}/pricing`);
      const header = page.locator("header");
      for (const control of [
        header.getByRole("link", { name: "Harbinger", exact: true }),
        header.getByRole("link", { name: "Sign up" }),
        header.getByRole("button", { name: "Menu" }),
      ]) {
        const box = await control.boundingBox();
        expect(box, `${control}`).not.toBeNull();
        expect(Math.min(box!.width, box!.height), `${control}`).toBeGreaterThanOrEqual(44);
      }
    });

    test("the header's menu marks the page you're on, and only it", async ({ page }) => {
      await visit(page, `${origins.www}/pricing`);
      await page.getByRole("button", { name: "Menu" }).click();
      const menu = page.getByRole("menu");
      await expect(menu.getByRole("menuitem", { name: "Pricing" })).toHaveAttribute("aria-current", "page");
      await expect(menu.locator("[aria-current]")).toHaveCount(1);
      await expect(menu.getByRole("menuitem", { name: "Docs" })).not.toHaveAttribute("aria-current");
    });

    // The docs fold the same way, and their menu offers what the row folds away: signing in, and the theme.
    test("the docs' header folds as the site's does, and its menu offers signing in", async ({ page }) => {
      await visit(page, `${origins.docs}/`);
      const header = page.locator("header");
      for (const control of [
        header.getByRole("link", { name: "Sign up" }),
        header.getByRole("button", { name: "Menu" }),
      ]) {
        const box = await control.boundingBox();
        expect(box, `${control}`).not.toBeNull();
        expect(Math.min(box!.width, box!.height), `${control}`).toBeGreaterThanOrEqual(44);
      }
      await expect(header.getByRole("link", { name: "Sign in" })).toBeHidden();
      await header.getByRole("button", { name: "Menu" }).click();
      const sheet = page.getByRole("dialog");
      // A button in look and role, as the sheet's API reference is, leading to the app's sign-in.
      await expect(sheet.getByRole("button", { name: "Sign in" })).toHaveAttribute("href", `${origins.app}/login`);
      await expect(sheet.getByRole("button", { name: /theme/i })).toBeVisible();
    });

    test("the footer's social links are big enough to tap, and the row fits the screen", async ({ page }) => {
      await visit(page, `${origins.www}/pricing`);
      const links = await page
        .locator("footer")
        .getByRole("link", { name: /^(Harbinger|Flagon) on / })
        .all();
      expect(links.length).toBeGreaterThan(0);
      for (const link of links) {
        const box = (await link.boundingBox())!;
        expect(Math.min(box.width, box.height), (await link.textContent()) ?? "").toBeGreaterThanOrEqual(44);
        expect(box.x + box.width).toBeLessThanOrEqual(390);
      }
      for (const logo of await page
        .locator("footer")
        .getByRole("img", { name: /coming soon$/ })
        .all()) {
        const { x, width } = (await logo.boundingBox())!;
        expect(x + width, (await logo.getAttribute("aria-label")) ?? "").toBeLessThanOrEqual(390);
      }
    });
  });

  test("a docs page's actions: Edit, Copy page, and the menu of more, which gives focus back", async ({ page }) => {
    // A team page: it has Edit, which the site's own pages don't.
    await visit(page, `${origins.docs}/engineering/accessibility`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("More ways to use this page"), 80);
    const names = seen.map((f) => f.name);
    expect(names.slice(-3)).toEqual(["Edit", "Copy page", "More ways to use this page"]);
    await keys.checkCurrent();
    await page.keyboard.press("Enter");
    const menu = page.getByRole("menu");
    await expect(menu).toBeVisible();
    await expect.poll(async () => (await focused(page))?.role).toBe("menuitem");
    const first = await focused(page);
    const next = await keys.press("ArrowDown");
    expect(next?.role).toBe("menuitem");
    expect(next?.name).not.toBe(first?.name);
    await page.keyboard.press("Escape");
    await expect(menu).toBeHidden();
    expect((await focused(page))?.name).toBe("More ways to use this page");
  });

  test("a docs page's credits: the date's tooltip shows on focus and Escape hides it", async ({ page }) => {
    await visit(page, `${origins.docs}/engineering/accessibility`);
    const trigger = page.locator("main [data-slot=tooltip-trigger]").first();
    // The date links to its commit, with the commit's subject in a tooltip, when the build had the page's history.
    test.skip((await trigger.count()) === 0, "built without the page's history: the date has no tooltip");
    const date = (await trigger.textContent())?.trim() ?? "";
    const keys = new Keyboard(page);
    await keys.tabTo(named(date), 120);
    const tooltip = page.locator("[data-slot=tooltip-content]");
    await expect(tooltip).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(tooltip).toBeHidden();
    expect((await focused(page))?.name, "focus stays on the date").toBe(date);
    await keys.checkCurrent();
  });

  test("search: its dialog takes focus, keeps it, closes on Escape and gives it back", async ({ page }) => {
    await visit(page, `${origins.docs}/get-started`);
    const keys = new Keyboard(page);
    await keys.tabTo(named(/^Search the docs…/));
    await keys.checkCurrent();
    await page.keyboard.press("Enter");
    const dialog = page.locator("[data-slot=dialog-content][data-open]");
    await expect(dialog).toBeVisible();
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Search the docs" });
    await page.keyboard.type("workspace");
    for (const key of ["Tab", "Tab", "Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab"]) {
      const f = await keys.press(key);
      expect(f?.inDialog, `${key} kept focus in the dialog`).toBe(true);
    }
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect.poll(async () => (await focused(page))?.name).toMatch(/^Search the docs…/);
    // And its shortcut, from anywhere on the page.
    await page.keyboard.press("Control+K");
    await expect(dialog).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  });

  test("signing in, by keyboard alone", async ({ page }) => {
    await visit(page, `${origins.app}/login`);
    const keys = new Keyboard(page);
    await keys.tabTo(named("Email address"), 20);
    // Another seeded member than the scan's, so the two never share the API's limit on tries for one address.
    await page.keyboard.type("jordan@harbinger.test");
    await keys.tabTo(named("Password"), 4);
    await page.keyboard.type("jordan-seeded-harbinger");
    await page.keyboard.press("Enter");
    await page.waitForURL(`${origins.app}/${workspace}`);
  });

  // Signed out, the app's / only comes back to signing in: the wordmark over signing in or up goes to the site instead.
  for (const path of ["/login", "/signup"]) {
    test(`the wordmark over ${path} goes to the site`, async ({ page }) => {
      await visit(page, origins.app + path);
      const wordmark = page
        .locator("main a")
        .filter({ has: page.locator("svg") })
        .first();
      // The install's site, as the app links it (SITE_PUBLIC_URL, this run's www).
      await expect(wordmark).toHaveAttribute("href", origins.www);
    });
  }
});

test.describe("signed in", () => {
  test.use({ storageState: memberState });

  test("the skip link skips to a settings page's content", async ({ page }) => {
    await visit(page, `${origins.app}/settings/profile`);
    const keys = new Keyboard(page);
    expect((await keys.press("Tab"))?.name).toBe("Skip to content");
    await page.keyboard.press("Enter");
    await keys.press("Tab");
    expect(await page.evaluate(() => document.getElementById("content")?.contains(document.activeElement))).toBe(true);
  });

  // The app's hint (its cookie on the parent domain, localhost's here) turns Sign in and Sign up into Open app.
  test("the site's header, signed in on the app, offers it", async ({ page }) => {
    await visit(page, `${origins.www}/pricing`);
    const keys = new Keyboard(page);
    const names = (await keys.tabTo(named("Open app"))).map((f) => f.name);
    expect(names).not.toContain("Sign in");
    expect(names).not.toContain("Sign up");
    await keys.checkCurrent();
    // The install's app, as www links it (APP_PUBLIC_URL, this run's app).
    expect(await page.getByRole("link", { name: "Open app" }).getAttribute("href")).toBe(`${origins.app}/`);
  });

  test("the docs' header, signed in on the app, offers it as the site's does", async ({ page }) => {
    await visit(page, `${origins.docs}/`);
    const header = page.locator("header");
    await expect(header.getByRole("link", { name: "Open app" })).toHaveAttribute("href", `${origins.app}/`);
    await expect(header.getByRole("link", { name: /^Sign (in|up)$/ })).toHaveCount(0);
  });

  // The account menu has one place, wherever you are signed in: the end of the page's header, after where you are
  // and before the page, never in a sidebar. By keyboard it opens, moves, and gives focus back on Escape, with
  // everything it offers: who you are, your settings, the theme, the docs and signing out.
  for (const path of [`/${workspace}`, `/${workspace}/settings/profile`, "/settings/profile"]) {
    test(`the account menu is at the header's end on ${path}, and Escape gives focus back`, async ({ page }) => {
      await visit(page, origins.app + path);
      await expectOneAccountMenu(page, 1280);
      const keys = new Keyboard(page);
      const seen = await keys.tabTo(named(/Your account$/), 80);
      const names = seen.map((f) => f.name);
      expect(names.indexOf("Harbinger home"), "where you are comes before your account").toBeGreaterThanOrEqual(0);
      await keys.checkCurrent();
      // It's the header's last stop: after it comes the page (or, on a page with nothing to focus, past it).
      await keys.press("Tab");
      expect(
        await page.evaluate(() => {
          const el = document.activeElement;
          return !el || el === document.body || document.getElementById("content")?.contains(el) === true;
        }),
        "after your account, the page",
      ).toBe(true);
      await page.getByRole("button", { name: "Your account" }).filter({ visible: true }).focus();
      await page.keyboard.press("Enter");
      const menu = page.getByRole("menu");
      await expect(menu).toBeVisible();
      await expect(menu).toContainText("sam@harbinger.test");
      for (const item of ["Settings", "Theme", "Docs", "Sign out"]) {
        await expect(menu.getByRole("menuitem", { name: item })).toBeVisible();
      }
      await expect.poll(async () => (await focused(page))?.role).toMatch(/^menu/);
      const first = await focused(page);
      const next = await keys.press("ArrowDown");
      expect(next?.role).toBe("menuitem");
      expect(next?.name).not.toBe(first?.name);
      await page.keyboard.press("Escape");
      await expect(menu).toBeHidden();
      expect((await focused(page))?.name).toMatch(/Your account$/);
    });
  }

  test.describe("on a phone", () => {
    test.use({ viewport: { width: 390, height: 844 } });

    // On a phone too: at the header's right, a finger's size, clear of the button that opens the sidebar's sheet, and
    // never in the sheet.
    for (const path of [`/${workspace}`, `/${workspace}/settings/profile`, "/settings/profile"]) {
      test(`the account menu is at the header's right on ${path}, clear of the sidebar's button`, async ({ page }) => {
        await visit(page, origins.app + path);
        const account = await expectOneAccountMenu(page, 390);
        const box = await account.boundingBox();
        expect(box?.height ?? 0).toBeGreaterThanOrEqual(44);
        const trigger = page.getByRole("button", { name: "Toggle Sidebar" }).filter({ visible: true });
        const opens = await trigger.boundingBox();
        expect(opens, "the sidebar's button is there").not.toBeNull();
        expect((opens?.x ?? 0) + (opens?.width ?? 0), "the two never overlap").toBeLessThan(box?.x ?? 0);
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
        await trigger.click();
        const sheet = page.locator("[data-sidebar=sidebar][data-mobile=true]");
        await expect(sheet).toBeVisible();
        await expect(sheet.getByRole("button", { name: "Your account" })).toHaveCount(0);
        await expect(sheet.getByText("sam@harbinger.test")).toHaveCount(0);
      });
    }
  });

  // Ask's panel, from the header: its message box takes focus as it opens, Tab stays inside, and Escape closes it and
  // gives focus back to the button.
  test("Ask's panel takes focus, keeps it, closes on Escape and gives it back", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    const keys = new Keyboard(page);
    await keys.tabTo(named("Ask"));
    await page.keyboard.press("Enter");
    const panel = page.getByRole("dialog", { name: "Ask" });
    await expect(panel).toBeVisible();
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Message Ask" });
    for (const key of ["Tab", "Tab", "Tab", "Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab", "Shift+Tab"]) {
      const f = await keys.press(key);
      expect(f?.inDialog, `${key} kept focus in the panel`).toBe(true);
    }
    await expect(panel.getByRole("log", { name: "Conversation with Ask" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
    await expect.poll(async () => (await focused(page))?.name).toBe("Ask");
  });

  // The header's Search, as focused() reads it: its word, and the shortcut's keys beside it, which its name leaves out.
  const search = /^Search(Ctrl|⌘)K$/;

  // The command palette, from the header's Search: a dialog whose box, a combobox over a listbox, takes focus; ↑ and ↓
  // move the selected row (aria-activedescendant) without moving focus, Tab stays inside, and Escape closes it and gives
  // focus back to Search. Its groups are named; the footer says the keys. Ctrl K opens it from anywhere.
  test("the command palette takes focus, moves by arrows, closes on Escape and gives it back", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}/members`);
    const keys = new Keyboard(page);
    await keys.tabTo(named(search));
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Search or ask" });
    await expect(dialog).toBeVisible();
    const box = dialog.getByRole("combobox", { name: "Search or ask" });
    await expect(box).toBeFocused();
    await expect(box).toHaveAttribute("aria-expanded", "true");
    const list = dialog.getByRole("listbox");
    await expect(box).toHaveAttribute("aria-controls", (await list.getAttribute("id")) ?? "");
    // Members was opened just now: it's the first of Recents, selected, then every other page.
    await expect(dialog.getByRole("group", { name: "Recents" })).toBeVisible();
    await expect(dialog.getByRole("group", { name: "Pages" })).toBeVisible();
    const selected = () => dialog.locator("[role=option][aria-selected=true]");
    await expect(selected()).toHaveCount(1);
    await expect(selected()).toContainText("Members");
    await expect(box).toHaveAttribute("aria-activedescendant", /.+/);
    const first = await box.getAttribute("aria-activedescendant");
    await page.keyboard.press("ArrowDown");
    await expect(box).toBeFocused();
    await expect(box).not.toHaveAttribute("aria-activedescendant", first ?? "");
    await page.keyboard.press("ArrowUp");
    await expect(box).toHaveAttribute("aria-activedescendant", first ?? "");
    await expect(dialog.locator("footer")).toContainText("to move");
    for (const key of ["Tab", "Tab", "Shift+Tab", "Shift+Tab"]) {
      const f = await keys.press(key);
      expect(f?.inDialog, `${key} kept focus in the palette`).toBe(true);
    }
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect.poll(async () => (await focused(page))?.name).toMatch(search);
    await page.keyboard.press("Control+K");
    await expect(dialog).toBeVisible();
    await page.keyboard.press("Control+K");
    await expect(dialog).toBeHidden();
  });

  // Typing narrows it to what matches, and Enter goes there; the page is noted among Recents, on the overview too.
  test("the command palette finds a page as you type, and Enter opens it", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    await page.keyboard.press("Control+K");
    const dialog = page.getByRole("dialog", { name: "Search or ask" });
    await expect(dialog).toBeVisible();
    await page.keyboard.type("webhooks");
    const selected = dialog.locator("[role=option][aria-selected=true]");
    await expect(selected).toContainText("Webhooks");
    await expect(selected).toContainText("Settings");
    // Ask AI is offered, last, whenever there's text.
    await expect(dialog.getByRole("option").last()).toContainText("Ask AI — “webhooks”");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/webhooks`);
    await expect(dialog).toBeHidden();
    await visit(page, `${origins.app}/${workspace}`);
    const recents = page.getByRole("region", { name: "Recents" });
    await expect(recents.getByRole("link", { name: "Settings / Webhooks" })).toBeVisible();
  });

  // Text nothing matches makes Ask AI the first row, selected: Enter opens Ask's panel with it sent as a new
  // conversation. The reply here is the test's own (the model's API is a closed port in this run).
  test("the command palette's Ask AI opens Ask with the question sent", async ({ page }) => {
    let sent: { conversation_id?: unknown; text?: unknown } | null = null;
    await page.route(`**/${workspace}/assistant`, async (route) => {
      sent = route.request().postDataJSON() as typeof sent;
      await route.fulfill({
        status: 200,
        headers: { "Content-Type": "text/event-stream" },
        body:
          'event: conversation\ndata: {"id":"conv_01kc54x3swfmn9p7jcbnq7z2mv"}\n\n' +
          'event: text\ndata: {"text":"Members invites them."}\n\n' +
          'event: done\ndata: {"message_id":"msg_01kc54x3swfmn9p7jcbnq7z2mv"}\n\n',
      });
    });
    await visit(page, `${origins.app}/${workspace}`);
    // The overview's field opens the same palette, what's typed into it carried over, however fast.
    await page.getByRole("button", { name: /^Search pages, apps and teams, or ask anything/ }).focus();
    await page.keyboard.type("how do I bring in my crew?");
    const dialog = page.getByRole("dialog", { name: "Search or ask" });
    const box = dialog.getByRole("combobox", { name: "Search or ask" });
    await expect(box).toBeFocused();
    await expect(box).toHaveValue("how do I bring in my crew?");
    const ask = dialog.getByRole("option", { name: /^Ask AI — “how do I bring in my crew\?”/ });
    await expect(ask).toHaveAttribute("aria-selected", "true");
    await expect(dialog.getByRole("option")).toHaveCount(1);
    await page.keyboard.press("Enter");
    const panel = page.getByRole("dialog", { name: "Ask" });
    await expect(panel).toBeVisible();
    await expect(dialog).toBeHidden();
    const log = panel.getByRole("log", { name: "Conversation with Ask" });
    await expect(log).toContainText("how do I bring in my crew?");
    await expect(log).toContainText("Members invites them.");
    expect(sent).toEqual({
      conversation_id: null,
      text: "how do I bring in my crew?",
      purpose: "assistant",
      page: expect.any(String),
    });
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true });
    await page.keyboard.press("Escape");
    await expect(panel).toBeHidden();
  });

  // The onboarding's questions as a form, from the keyboard: an answer picked with Space, the recommendation asked
  // for with Enter, and what it recommends offered with nothing picked, starting from the core beside it.
  test("the onboarding form answers from the keyboard, and picks nothing for you", async ({ page }) => {
    await visit(page, `${origins.app}/new/${workspace}?form`);
    const keys = new Keyboard(page);
    await keys.tabTo(named("We do work at our customers' places"));
    await page.keyboard.press("Space");
    await expect(page.getByRole("checkbox", { name: "We do work at our customers' places" })).toBeChecked();
    await keys.tabTo(named("See what fits"));
    await page.keyboard.press("Enter");
    const fits = page.getByRole("checkbox", { name: "Field service bundle" });
    await expect(fits).toBeVisible();
    await expect(fits).not.toBeChecked();
    await expect(page.getByRole("button", { name: "Save what I picked" })).toBeDisabled();
    await expect(page.getByRole("button", { name: "Start from the core" })).toBeEnabled();
    await keys.tabTo(named("Field service bundle"), 20, "Shift+Tab");
    await page.keyboard.press("Space");
    await expect(page.getByRole("button", { name: "Save what I picked" })).toBeEnabled();
  });

  // Each dialog's field takes focus by autoFocus, before the dialog notes where focus came from: each names its opener.
  for (const [path, opener] of [
    ["/settings/emails", "Add an address"],
    [`/${workspace}/members/invitations`, "Invite someone"],
  ]) {
    test(`a dialog (${opener}) takes focus, keeps it, closes on Escape and gives it back`, async ({ page }) => {
      await visit(page, origins.app + path);
      const keys = new Keyboard(page);
      await keys.tabTo(named(opener));
      await page.keyboard.press("Enter");
      const dialog = page.getByRole("dialog", { name: opener });
      await expect(dialog).toBeVisible();
      // Into its first field.
      await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Email" });
      for (const key of [
        "Tab",
        "Tab",
        "Tab",
        "Tab",
        "Tab",
        "Tab",
        "Shift+Tab",
        "Shift+Tab",
        "Shift+Tab",
        "Shift+Tab",
      ]) {
        const f = await keys.press(key);
        expect(f?.inDialog, `${key} kept focus in the dialog`).toBe(true);
      }
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect.poll(async () => (await focused(page))?.name).toBe(opener);
    });
  }

  // An address is found as it's typed, from the geocoder (the fake one, here), picked by arrows and Enter, which fills
  // in its parts; typing it in yourself is always offered last; and where it is on the map is said in words.
  test("an address is found as it's typed, chosen by keyboard, and placed on the map", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}/customers`);
    await page.getByRole("link", { name: "Accessibility Works" }).first().click();
    await page.waitForURL(/\/customers\/customer_[0-9a-z]{26}$/);
    const keys = new Keyboard(page);
    // Past the workspace's whole navigation and the customer's header first.
    await keys.tabTo(named("Add a place"), 60);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Add a place" });
    await expect(dialog).toBeVisible();
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Name" });
    await page.keyboard.type("Office");
    await keys.tabTo(named("Find the address"));
    await page.keyboard.type("1000 King");
    const options = page.getByRole("option");
    await expect(options.first()).toHaveText(/1000 N King St/);
    await expect(options.last()).toHaveText("Enter the address yourself");
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await expect(dialog.getByLabel("Address line 1")).toHaveValue("1000 N King St");
    await expect(dialog.getByLabel("Town or city")).toHaveValue("Wilmington");
    await keys.tabTo(named("Find it on the map"));
    await page.keyboard.press("Enter");
    await expect(dialog.getByRole("status")).toHaveText(/^To the building, at 39\.\d{6}, -75\.\d{6}\.$/);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  });

  // Recording products applied, by keyboard: the form correcting the record the member made as they signed in
  // (auth.setup.ts) opens on its product, keeps focus through its fields, and gives it back to Correct on Escape.
  test("the products applied form takes focus, keeps it, closes on Escape and gives it back", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}/application-records`);
    await page
      .getByRole("link", { name: /^Sample concentrate/ })
      .first()
      .click();
    await page.waitForURL((url) => /\/application-records\/apprecord_[0-9a-z]{26}$/.test(url.pathname));
    const keys = new Keyboard(page);
    await keys.tabTo(named("Correct"));
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: /^Correct the record of / });
    await expect(dialog).toBeVisible();
    await expect.poll(async () => focused(page)).toMatchObject({ inDialog: true, name: "Product" });
    for (let i = 0; i < 30; i++) {
      const f = await keys.press(i < 20 ? "Tab" : "Shift+Tab");
      expect(f?.inDialog, "Tab kept focus in the dialog").toBe(true);
    }
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect.poll(async () => (await focused(page))?.name).toBe("Correct");
  });

  // A highlighted menu row recolors what's inside it; a workspace's tile keeps its own colors, hovered or focused by
  // the keyboard, in both themes.
  for (const scheme of ["light", "dark"] as const) {
    test(`the switcher's workspace tiles keep their colors, highlighted (${scheme})`, async ({ page }) => {
      await page.emulateMedia({ colorScheme: scheme });
      await visit(page, `${origins.app}/${workspace}`);
      const trigger = page.locator("[data-sidebar=header] [data-slot=dropdown-menu-trigger]");
      const colors = (tile: Locator) =>
        tile.evaluate((el) => [getComputedStyle(el).color, getComputedStyle(el).backgroundColor]);
      const resting = await colors(trigger.locator("[data-tile]"));
      await trigger.click();
      const row = page
        .getByRole("menuitem")
        .filter({ has: page.locator("[data-tile]") })
        .first();
      await row.hover();
      await expect(row).toHaveAttribute("data-highlighted", "");
      expect(await colors(row.locator("[data-tile]")), "hovered").toEqual(resting);
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("ArrowUp");
      await expect(row).toBeFocused();
      expect(await colors(row.locator("[data-tile]")), "focused").toEqual(resting);
    });
  }

  // A map is worked by its buttons, never by pointing alone: zoom in and out and show everything, each showing focus,
  // and drawing an area corner by corner at the map's center, taking one back and clearing it, each said as it's done.
  test("a map's controls and drawing an area, by keyboard", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}/territories/new`);
    const controls = page.getByRole("group", { name: "Map controls" });
    await expect(controls.getByRole("button", { name: "Zoom in" })).toBeEnabled();
    // From the form's last field before the map, past the map itself, which takes focus to pan by the arrow keys.
    await page.locator("#territory-postal-codes").focus();
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Zoom in"), 5);
    expect(seen.map((f) => f.name)).toEqual(["The territory's area", "Zoom in"]);
    await page.keyboard.press("Enter");
    expect((await keys.press("Tab"))?.name).toBe("Zoom out");
    await page.keyboard.press("Enter");
    expect((await keys.press("Tab"))?.name).toBe("Show everything");
    await page.keyboard.press("Enter");

    const said = page.getByText(/^(No area drawn|\d+ corners? drawn)\.$/);
    await expect(said).toHaveText("No area drawn.");
    await keys.tabTo(named("Add corner at the center"));
    for (let i = 0; i < 3; i++) await page.keyboard.press("Enter");
    await expect(said).toHaveText("3 corners drawn.");
    expect((await keys.press("Tab"))?.name).toBe("Take back a corner");
    await page.keyboard.press("Enter");
    await expect(said).toHaveText("2 corners drawn.");
    expect((await keys.press("Tab"))?.name).toBe("Clear the area");
    await page.keyboard.press("Enter");
    await expect(said).toHaveText("No area drawn.");
  });

  // Every page is a link. Collapsed to icons, each row, the first under a group's hidden label included, still names
  // itself when pointed at. The workspace's own pages are its apps' (Relationships, and Sales and Field service once
  // installed, as the member's workspace has them) and its people, each group under its heading; what configures it is in its settings, grouped under their headings, every
  // one of them built.
  test("a workspace's sidebar and its settings link every page", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    const nav = page.getByRole("navigation", { name: "Workspace" });
    for (const name of [
      "Overview",
      "Agreements",
      "Contacts",
      "Customers",
      "Pipeline",
      "Deals",
      "Catalog",
      "Schedule",
      "Jobs",
      "Dispatch",
      "My day",
      "Members",
      "Invitations",
      "Teams",
      "Objects",
      "Apps",
      "Settings",
    ]) {
      await expect(nav.getByRole("link", { name, exact: true })).toBeVisible();
    }
    for (const name of ["Service", "Relationships", "Sales", "Operations", "Field service", "People"]) {
      await expect(nav.getByRole("heading", { name, exact: true })).toBeVisible();
    }

    await visit(page, `${origins.app}/${workspace}/settings/profile`);
    const settings = page.getByRole("navigation", { name: "Workspace settings" });
    for (const name of [
      "Access",
      "Integrations",
      "Automation",
      "Security",
      "Third-party access",
      "Archive",
      "Developer settings",
    ]) {
      await expect(settings.getByRole("heading", { name, exact: true })).toBeVisible();
    }
    for (const name of [
      "General",
      "Billing and plans",
      "Integrations",
      "Authentication security",
      "Webhooks",
      "Verified domains",
      "Directory sync",
      "Authorized apps",
      "Installed apps",
      "Access tokens",
      "Token lifetime",
      "Agents and MCP",
      "Security log",
    ]) {
      await expect(settings.getByRole("link", { name, exact: true })).toBeVisible();
    }
    // Each kind of app once: those it builds, Registered apps; those reaching it, Authorized apps.
    await expect(settings.getByRole("link", { name: "Registered apps", exact: true })).toHaveCount(1);
    await expect(settings.locator("[data-soon]")).toHaveCount(0);

    await page.getByRole("button", { name: "Collapse sidebar" }).click();
    await settings.getByRole("link", { name: "Verified domains", exact: true }).hover();
    await expect(page.locator("[data-slot=tooltip-content]", { hasText: /^Verified domains$/ })).toBeVisible();
    await settings.getByRole("link", { name: "Agents and MCP", exact: true }).hover();
    await expect(page.locator("[data-slot=tooltip-content]", { hasText: /^Agents and MCP$/ })).toBeVisible();
    await page.getByRole("button", { name: "Expand sidebar" }).click();
  });

  // Settings drill in from the workspace's sidebar and back out, by the address: a link, back and forward all land on
  // the right side. Only the side shown is there for a keyboard or a screen reader, its nav named for it, and someone
  // who went in or out from the sidebar lands in the side now shown: on the page they're on, or the way they went in.
  test("a workspace's settings drill in from its sidebar and back, by keyboard", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    const main = page.getByRole("navigation", { name: "Workspace", exact: true });
    const settings = page.getByRole("navigation", { name: "Workspace settings" });
    await expect(settings).toHaveCount(0);

    await main.getByRole("link", { name: "Settings", exact: true }).focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/profile`);
    await expect(settings).toBeVisible();
    await expect(main).toHaveCount(0);
    await expect(settings.getByRole("link", { name: "General", exact: true })).toHaveAttribute("aria-current", "page");
    await expect.poll(async () => (await focused(page))?.name).toBe("General");

    // Deeper under a setting, it's still that setting's.
    await settings.getByRole("link", { name: "Verified domains", exact: true }).click();
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/domains`);
    await expect(settings.getByRole("link", { name: "Verified domains", exact: true })).toHaveAttribute(
      "aria-current",
      "page",
    );

    await page.getByRole("link", { name: /Back to the workspace/ }).focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(`${origins.app}/${workspace}`);
    await expect(main).toBeVisible();
    await expect(settings).toHaveCount(0);
    await expect.poll(async () => (await focused(page))?.name).toBe("Settings");

    await page.goBack();
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/domains`);
    await expect(settings).toBeVisible();
    await expect(main).toHaveCount(0);
    await page.goForward();
    await expect(main).toBeVisible();
    await expect(settings).toHaveCount(0);
  });

  // The workspace and its settings share one frame: going between them changes the sidebar's pages and the header's
  // breadcrumbs, never the sidebar's foot or your account at the header's end. Your account is the same element all the
  // way, never loaded again behind its skeleton.
  test("going to the workspace's settings and back keeps the header's account as it was", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    const header = page.locator("header").filter({ visible: true });
    const account = header.locator("[data-account-menu]");
    await expect(account).toBeVisible();
    await account.evaluate((el) => (el.dataset.kept = "yes"));
    // Any skeleton drawn in the header from here on.
    await header.evaluate((el) => {
      const seen: string[] = [];
      (window as unknown as { headerSkeletons: string[] }).headerSkeletons = seen;
      new MutationObserver(() => {
        if (el.querySelector("[data-skeleton]")) seen.push("skeleton");
      }).observe(el, { childList: true, subtree: true });
    });
    const resources = page.getByRole("navigation", { name: "Resources" });
    await expect(resources.getByRole("link", { name: "Status, on the status page" })).toBeVisible();
    await resources.evaluate((el) => (el.dataset.kept = "yes"));

    await page.getByRole("link", { name: "Settings", exact: true }).click();
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/profile`);
    await expect(page.getByRole("navigation", { name: "Workspace settings" })).toBeVisible();
    await page.getByRole("link", { name: /Back to the workspace/ }).click();
    await expect(page).toHaveURL(`${origins.app}/${workspace}`);
    await expect(page.getByRole("navigation", { name: "Workspace" })).toBeVisible();

    expect(await account.evaluate((el) => el.dataset.kept), "the same account, not a new one").toBe("yes");
    expect(await resources.evaluate((el) => el.dataset.kept), "the same resources, not new ones").toBe("yes");
    expect(await page.evaluate(() => (window as unknown as { headerSkeletons: string[] }).headerSkeletons)).toEqual([]);
  });

  // The product's resources sit in every sidebar's foot, each leaving the app and saying where for; collapsed, their
  // tooltips name them.
  test("every sidebar has the product's resources at its foot", async ({ page }) => {
    for (const path of [`/${workspace}`, `/${workspace}/settings/profile`, "/settings/profile"]) {
      await visit(page, origins.app + path);
      const resources = page.getByRole("navigation", { name: "Resources" });
      for (const name of ["Docs, on the docs site", "Status, on the status page", "Help, by email"]) {
        await expect(resources.getByRole("link", { name, exact: true })).toBeVisible();
      }
      await expect(resources.locator("[data-status=unknown]")).toHaveCount(1);
    }
    await page.getByRole("button", { name: "Collapse sidebar" }).click();
    await page.getByRole("link", { name: "Status, on the status page" }).hover();
    await expect(page.locator("[data-slot=tooltip-content]", { hasText: /^Status$/ })).toBeVisible();
    await page.getByRole("button", { name: "Expand sidebar" }).click();
  });

  // A workspace and a person's own settings never mix: the workspace's sidebar and its settings' link only under the
  // workspace's address, never to anyone's own settings (/settings) or elsewhere in the app; and your
  // settings link only to your own, never into a workspace. The account menu is the way between them.
  test("the workspace's navs stay in the workspace, and your settings stay yours", async ({ page }) => {
    // Each link's address, resolved.
    const links = (nav: string) =>
      page
        .getByRole("navigation", { name: nav, exact: true })
        .locator("a[href]")
        .evaluateAll((as) => as.map((a) => ({ href: (a as HTMLAnchorElement).href })));
    const app = (href: string) => new URL(href).origin === origins.app;
    const inWorkspace = ({ href }: { href: string }) => {
      if (!app(href)) {
        return false;
      }
      const { pathname } = new URL(href);
      return pathname === `/${workspace}` || pathname.startsWith(`/${workspace}/`);
    };
    for (const [path, nav] of [
      [`/${workspace}`, "Workspace"],
      [`/${workspace}/settings/profile`, "Workspace settings"],
    ]) {
      await visit(page, origins.app + path);
      const found = await links(nav);
      expect(found.length, `${nav} links somewhere`).toBeGreaterThan(0);
      expect(
        found.filter((link) => !inWorkspace(link)).map((link) => link.href),
        `${nav} links outside the workspace`,
      ).toEqual([]);
    }
    // Your pages: your settings, and making a workspace, which is yours until it's made.
    const yours = (href: string) => {
      const { pathname } = new URL(href);
      return pathname === "/new" || pathname === "/settings" || pathname.startsWith("/settings/");
    };
    await visit(page, `${origins.app}/settings/profile`);
    const own = await links("Settings");
    expect(own.length).toBeGreaterThan(0);
    expect(
      own.filter(({ href }) => !app(href) || !yours(href)).map((link) => link.href),
      "your settings link outside your pages",
    ).toEqual([]);
  });

  // Your settings are told apart from a workspace where a workspace names itself: the way back to the workspace you
  // came from heads their sidebar, outside their nav, and the tab's title and the breadcrumbs say they're yours.
  test("your settings say whose they are, and lead back to the workspace you came from", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    // The workspace's name, as the overview's title has it.
    const name = (await page.title()).split(" · ")[0];
    expect(name).toBeTruthy();
    await visit(page, `${origins.app}/settings/profile`);
    await expect(page).toHaveTitle("Profile · Your settings · Harbinger");
    await expect(page.getByRole("navigation", { name: /breadcrumb/i })).toContainText("Your settings");
    const back = page.getByRole("link", { name: `Back to ${name}`, exact: true }).filter({ visible: true });
    await expect(back).toHaveCount(1);
    await expect(
      page.getByRole("navigation", { name: "Settings", exact: true }).getByRole("link", { name: /^Back to/ }),
    ).toHaveCount(0);
    await back.focus();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(`${origins.app}/${workspace}`);
  });

  // The workspace, its settings and yours are three layouts with one sidebar between them: collapsed or expanded,
  // and its width, carry from each to the others, by link, back and forward, and a reload, whatever the router held
  // of a page from before the change.
  test("the sidebar's state and width carry between the workspace, its settings and yours", async ({ page }) => {
    // Nothing that differs from the server's page as it hydrates (React's errors 418 and 423, minified in a build).
    const mismatches: string[] = [];
    page.on("console", (m) => {
      if (m.type() === "error" && /hydrat|#418|#423/i.test(m.text())) {
        mismatches.push(m.text());
      }
    });
    // The router keeps a layout it left, hidden, to show again: only what's shown counts.
    const sidebar = page.locator("[data-slot=sidebar]").filter({ visible: true });
    const wrapper = page.locator("[data-slot=sidebar-wrapper]").filter({ visible: true });
    const toSettings = async () => {
      // The account streams into the header's end: open its menu once it's there to open.
      const item = page.getByRole("menuitem", { name: "Settings" });
      await expect(async () => {
        await page.locator("[data-account-menu]").filter({ visible: true }).click();
        await expect(item).toBeVisible({ timeout: 1_000 });
      }).toPass();
      await item.click();
      await expect(page).toHaveURL(`${origins.app}/settings/profile`);
    };
    const toWorkspaceSettings = async () => {
      await page.getByRole("link", { name: "Settings", exact: true }).click();
      await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/profile`);
    };
    const expectState = async (state: "collapsed" | "expanded", width?: string) => {
      await expect(sidebar).toHaveAttribute("data-state", state);
      if (width) {
        await expect.poll(() => wrapper.evaluate((el) => el.style.getPropertyValue("--sidebar-width"))).toBe(width);
      }
    };

    await visit(page, `${origins.app}/${workspace}`);
    await expectState("expanded");
    await page.getByRole("button", { name: "Collapse sidebar" }).click();
    await expectState("collapsed");
    await toWorkspaceSettings();
    await expectState("collapsed");
    await toSettings();
    await expectState("collapsed");
    await page.getByRole("button", { name: "Expand sidebar" }).click();
    await expectState("expanded");
    await page.goBack();
    await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/profile`);
    await expectState("expanded");
    await page.goBack();
    await expect(page).toHaveURL(`${origins.app}/${workspace}`);
    await expectState("expanded");
    await page.goForward();
    await expectState("expanded");
    await page.reload();
    await expectState("expanded");

    // Its width, the same way: widest in the workspace's settings, narrowest in yours.
    await page.getByRole("separator", { name: "Resize sidebar" }).press("End");
    await expectState("expanded", "416px");
    await toSettings();
    await expectState("expanded", "416px");
    await page.getByRole("separator", { name: "Resize sidebar" }).press("Home");
    await expectState("expanded", "208px");
    await page.goBack();
    await expectState("expanded", "208px");
    await page.goBack();
    await expectState("expanded", "208px");
    await page.reload();
    await expectState("expanded", "208px");
    expect(mismatches).toEqual([]);
  });

  test.describe(() => {
    // Its transitions run, as they do for anyone who hasn't asked for less motion.
    test.use({ reducedMotion: "no-preference" });

    // A layout the router shows again comes back with its sidebar as it was when it was left, which the provider puts
    // right before it's painted: arriving, the sidebar is as it was last left, at once, never easing into it.
    test("a layout shown again has the sidebar as it was left, without easing into it", async ({ page }) => {
      // Every transition of the sidebar's size, or its rows', from the moment it's cleared.
      await page.addInitScript(() => {
        const runs: string[] = [];
        (window as unknown as { sidebarTransitions: string[] }).sidebarTransitions = runs;
        document.addEventListener("transitionrun", (e) => {
          const target = e.target as Element;
          if (target.closest("[data-slot=sidebar]") && /width|left|right|height|padding|margin/.test(e.propertyName)) {
            runs.push(`${target.getAttribute("data-slot") ?? target.tagName} ${e.propertyName}`);
          }
        });
      });
      const transitions = () =>
        page.evaluate(() => (window as unknown as { sidebarTransitions: string[] }).sidebarTransitions.splice(0));
      // Two frames, for any transition the last change started to have started.
      const frames = () =>
        page.evaluate(() => new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))));
      const sidebar = page.locator("[data-slot=sidebar]").filter({ visible: true });
      const arrive = async (go: () => Promise<unknown>, url: string, state: "collapsed" | "expanded") => {
        await frames();
        await transitions();
        await go();
        await expect(page).toHaveURL(url);
        await expect(sidebar).toHaveAttribute("data-state", state);
        await frames();
        expect(await transitions(), `arriving at ${url}`).toEqual([]);
      };
      const toSettings = async () => {
        const item = page.getByRole("menuitem", { name: "Settings" });
        await expect(async () => {
          await page.locator("[data-account-menu]").filter({ visible: true }).click();
          await expect(item).toBeVisible({ timeout: 1_000 });
        }).toPass();
        await item.click();
      };

      // All three layouts, drawn open.
      await visit(page, `${origins.app}/${workspace}`);
      await page.getByRole("link", { name: "Settings", exact: true }).click();
      await expect(page).toHaveURL(`${origins.app}/${workspace}/settings/profile`);
      await toSettings();
      await expect(page).toHaveURL(`${origins.app}/settings/profile`);
      await expect(sidebar).toHaveAttribute("data-state", "expanded");

      // Collapsed in your settings, then back to the workspace's settings and the workspace, each left open.
      await page.getByRole("button", { name: "Collapse sidebar" }).click();
      await arrive(() => page.goBack(), `${origins.app}/${workspace}/settings/profile`, "collapsed");
      await arrive(
        () => page.getByRole("link", { name: /Back to the workspace/ }).click(),
        `${origins.app}/${workspace}`,
        "collapsed",
      );

      // Expanded in the workspace, then to your settings, left collapsed.
      await page.getByRole("button", { name: "Expand sidebar" }).click();
      await arrive(toSettings, `${origins.app}/settings/profile`, "expanded");
    });
  });

  // A workspace's people are its pages, in its own sidebar, never its settings': the settings' sidebar lists only
  // what configures it, and their addresses under settings redirect to them, their query kept.
  test("members and invitations are workspace pages, and their settings addresses redirect to them", async ({
    page,
  }) => {
    for (const [from, to, current] of [
      [`/${workspace}/settings/members?ref=x`, `/${workspace}/members?ref=x`, "Members"],
      [`/${workspace}/settings/invitations`, `/${workspace}/members/invitations`, "Invitations"],
    ]) {
      await visit(page, origins.app + from);
      await expect(page).toHaveURL(origins.app + to);
      const nav = page.getByRole("navigation", { name: "Workspace" });
      await expect(nav.getByRole("link", { name: current, exact: true })).toHaveAttribute("aria-current", "page");
    }
    await visit(page, `${origins.app}/${workspace}/settings/profile`);
    const settings = page.getByRole("navigation", { name: "Workspace settings" });
    await expect(settings.getByRole("link", { name: "General", exact: true })).toBeVisible();
    for (const name of ["Members", "Invitations"]) {
      await expect(settings.getByText(name, { exact: true })).toHaveCount(0);
    }
  });

  test("a workspace's sidebar, collapsed and expanded, by keyboard", async ({ page }) => {
    await visit(page, `${origins.app}/${workspace}`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Collapse sidebar"));
    expect(seen.length, "the sidebar's links come before its collapse button").toBeGreaterThan(2);
    const sidebar = page.locator("[data-slot=sidebar][data-state]").first();
    await expect(sidebar).toHaveAttribute("data-state", "expanded");

    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "collapsed");
    expect((await focused(page))?.name, "focus stays on the button").toBe("Expand sidebar");
    // Collapsed to icons, each still says what it is and shows focus.
    const back = await keys.tabTo(named("Skip to content"), 40, "Shift+Tab");
    for (const f of back) expect(f.name, `a ${f.tag} with no name, collapsed`).toBeTruthy();

    await keys.tabTo(named("Expand sidebar"));
    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "expanded");
    expect((await focused(page))?.name).toBe("Collapse sidebar");
  });

  test("a workspace's sidebar resized by keyboard, from its edge", async ({ page, context }) => {
    // Its own width, never one another test left.
    await context.clearCookies({ name: "sidebar_width" });
    await page.goto(`${origins.app}/${workspace}`);
    const keys = new Keyboard(page);
    const seen = await keys.tabTo(named("Resize sidebar"));
    expect(seen.at(-1)?.role).toBe("separator");
    await keys.checkCurrent();

    const handle = page.getByRole("separator", { name: "Resize sidebar" });
    const container = page.locator("[data-slot=sidebar-container]");
    const width = async () => Math.round((await container.boundingBox())?.width ?? 0);
    await expect(handle).toHaveAttribute("aria-orientation", "vertical");
    await expect(handle).toHaveAttribute("aria-valuemin", "208");
    await expect(handle).toHaveAttribute("aria-valuemax", "416");
    await expect(handle).toHaveAttribute("aria-valuenow", "256");

    await page.keyboard.press("ArrowRight");
    await expect(handle).toHaveAttribute("aria-valuenow", "272");
    await expect.poll(width).toBe(272);
    await page.keyboard.press("Shift+ArrowLeft");
    await expect(handle).toHaveAttribute("aria-valuenow", "208");
    await page.keyboard.press("End");
    await expect(handle).toHaveAttribute("aria-valuenow", "416");
    await expect.poll(width).toBe(416);
    await page.keyboard.press("Home");
    await expect(handle).toHaveAttribute("aria-valuenow", "208");

    // Enter collapses it, and focus stays on the handle; again, it opens at its width.
    const sidebar = page.locator("[data-slot=sidebar][data-state]").first();
    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "collapsed");
    await expect(handle).toHaveAttribute("aria-valuetext", "Collapsed");
    expect((await focused(page))?.name).toBe("Resize sidebar");
    await page.keyboard.press("Enter");
    await expect(sidebar).toHaveAttribute("data-state", "expanded");
    await expect(handle).toHaveAttribute("aria-valuenow", "208");

    // Kept: the next page is drawn at it by the server.
    await page.keyboard.press("End");
    await page.reload();
    await expect(page.getByRole("separator", { name: "Resize sidebar" })).toHaveAttribute("aria-valuenow", "416");
    expect(await width()).toBe(416);
  });
});

// Someone in no workspace, the seeded account new to Harbinger, whom the member invited as they signed in
// (auth.setup.ts): where they land, making their first workspace, is a focused page, outside every sidebar: the form,
// the invitation under it, and only the way out to their workspaces and their account menu at the top right. In
// their settings, with no workspace to go back to, the way back is making one.
test.describe("signed in, in no workspace", () => {
  test.use({ storageState: inviteeState });

  test("making your first workspace is one focused page, the form first, then the way out", async ({ page }) => {
    await visit(page, `${origins.app}/new`);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Make your first workspace");
    // No sidebar, no settings' nav: one task.
    await expect(page.getByRole("navigation", { name: "Settings", exact: true })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Toggle Sidebar" })).toHaveCount(0);
    // The way out: their workspaces, where their invitations are, never home, which would only come back here.
    await expect(page.getByRole("link", { name: "Your workspaces", exact: true })).toHaveAttribute(
      "href",
      "/settings/workspaces",
    );
    // Billing is on in this run: the plan, Free chosen, the first workspace's to have.
    const plan = page.getByRole("radiogroup");
    await expect(plan.getByRole("radio", { name: /^Free/ })).toBeChecked();
    await expect(plan.getByRole("radio", { name: /^Pay as you go/ })).toBeEnabled();
    // The invitation, under the form.
    await expect(page.getByText("Northwind Supply invited you.")).toBeVisible();
    await expect(page.getByRole("link", { name: "See the invitation" })).toHaveAttribute(
      "href",
      /^\/invitations\/invite_[0-7][0-9a-hjkmnp-tv-z]{25}$/,
    );

    // Focus starts in the name; then the address, the plan, and the button, each showing it has focus.
    const keys = new Keyboard(page);
    expect((await focused(page))?.name).toBe("Name");
    expect((await keys.press("Tab"))?.name).toMatch(/^Address/);
    expect((await keys.press("Tab"))?.role).toBe("radio");
    // Arrows move the choice, as a radio group's do; the button says what it'll do.
    await keys.press("ArrowRight");
    await expect(plan.getByRole("radio", { name: /^Pay as you go/ })).toBeChecked();
    await expect(page.getByRole("button", { name: "Create and add a card" })).toBeVisible();
    await keys.press("ArrowLeft");
    await expect(page.getByRole("button", { name: "Create workspace" })).toBeVisible();
    expect((await keys.press("Tab"))?.name).toBe("Create workspace");
    await keys.checkCurrent();

    // The way out, by keyboard, from the top of the page.
    await page.keyboard.press("Shift+Tab");
    await keys.tabTo(named("Your workspaces"), 60, "Shift+Tab");
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(`${origins.app}/settings/workspaces`);
  });

  test("the address can ask for a plan, and gets it where it's open", async ({ page }) => {
    await visit(page, `${origins.app}/new?plan=pay-as-you-go`);
    await expect(page.getByRole("radio", { name: /^Pay as you go/ })).toBeChecked();
    await expect(page.getByRole("button", { name: "Create and add a card" })).toBeVisible();
  });

  test("in your settings, with no workspace to go back to, the way back is making one", async ({ page }) => {
    await visit(page, `${origins.app}/settings/profile`);
    await expect(page.getByRole("link", { name: "Make a workspace", exact: true })).toHaveAttribute("href", "/new");
    await expect(page.getByRole("link", { name: /^Back to/ })).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Open a workspace" })).toHaveCount(0);
  });

  test.describe(() => {
    test.use({ viewport: { width: 390, height: 844 } });

    test("on a phone, the page fits, its controls take a finger, and the way out keeps its name", async ({ page }) => {
      await visit(page, `${origins.app}/new`);
      expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
      await expectOneAccountMenu(page, 390);
      const out = page.getByRole("link", { name: "Your workspaces", exact: true });
      await expect(out).toBeVisible();
      for (const control of [
        out,
        page.getByRole("button", { name: "Your account" }),
        page.getByRole("textbox", { name: "Name" }),
        page.getByRole("button", { name: "Create workspace" }),
      ]) {
        expect((await control.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
      }
      const keys = new Keyboard(page);
      await keys.tabTo(named("Your workspaces"), 20, "Shift+Tab");
      await keys.checkCurrent();
      await page.keyboard.press("Enter");
      await expect(page).toHaveURL(`${origins.app}/settings/workspaces`);
    });
  });
});

// Someone in several workspaces, the seeded account in two (auth.setup.ts), who landed on choosing one as they signed
// in: each workspace a link named by its name first, then its address and their role there, in a list a screen reader
// names; Enter opens one; coming back, the one they were last in comes first, marked so; and making another is under
// them.
test.describe("signed in, in several workspaces", () => {
  test.use({ storageState: severalState });

  const slugs: Record<string, string> = {
    "Bluebird Services": "bluebird-services",
    "Northwind Supply": "northwind-supply",
  };
  // The workspace a focused link is for, from its text as focused() reads it (its mark's letter included).
  const workspaceOf = (name: string) => Object.keys(slugs).find((w) => name.includes(w));

  test("choosing a workspace: each a link, opened by Enter, the last one opened first after", async ({ page }) => {
    await visit(page, `${origins.app}/workspaces`);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Choose a workspace");
    const list = page.getByRole("list", { name: "Your workspaces" });
    await expect(list.getByRole("link")).toHaveCount(2);
    await expect(list.getByRole("link", { name: /^Bluebird Services\b/ })).toHaveAccessibleName(
      /\/bluebird-services\s*Owner$/,
    );
    await expect(list.getByRole("link", { name: /^Northwind Supply\b/ })).toHaveAccessibleName(
      /\/northwind-supply\s*Admin$/,
    );
    await expect(list.getByRole("link", { name: /Last opened/ })).toHaveCount(0);
    await expect(page.getByRole("link", { name: "New workspace" })).toHaveAttribute("href", "/new");

    // Both workspaces, one after the other, then making another: each showing it has focus.
    const keys = new Keyboard(page);
    const seen = (await keys.tabTo(named("New workspace"))).map((f) => f.name);
    const inOrder = seen.map(workspaceOf).filter((w) => w !== undefined);
    expect(inOrder).toHaveLength(2);
    expect(seen.slice(-3).map((name) => workspaceOf(name) ?? name)).toEqual([...inOrder, "New workspace"]);

    // The second, a step back, opened by Enter.
    const second = inOrder[1];
    const back = await keys.press("Shift+Tab");
    expect(workspaceOf(back?.name ?? "")).toBe(second);
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(new RegExp(`/${slugs[second]}(?:[/?#]|$)`));
    await expect
      .poll(async () => (await page.context().cookies()).find((c) => c.name === "last_workspace")?.value)
      .toBe(slugs[second]);

    // Back to choosing: the one just opened comes first, and says it was the last opened.
    await visit(page, `${origins.app}/workspaces`);
    const first = list.getByRole("link").first();
    await expect(first).toHaveAccessibleName(new RegExp(`^${second}\\b.*Last opened$`));
  });
});
