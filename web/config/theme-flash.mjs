// Proves the theme's first painted frame is right (make theme-flash): every page below, under a dark and a light
// system, with no choice stored, auto stored, light stored and dark stored, normally and with the CPU slowed six times.
// It reads the page's colors in the first animation frame (an init script registers it before the page's own scripts,
// and the browser runs it just before it paints its first frame), and in every frame after it for two seconds, and
// saves the first frame the compositor drew; it fails if any of them shows the other theme. It fails too on a refused
// script or style (a Content-Security-Policy violation) or a hydration error, on a page with JavaScript off that isn't
// already the right theme, and unless a theme chosen with the toggle holds after a reload.
//
// Against production builds, which keep the real Content-Security-Policy, with the API seeded (seed --missing) for
// the signed-in page, which it signs in to through the login page:
//   env -u APP_ENV make build-web
//   pnpm --filter @harbinger/config exec playwright install chromium
//   APP_ENV=local PORT=18680 go run ./cmd/harbinger serve
//   cd web/www && APP_ENV=local pnpm exec next start -p 13680
//   cd web/app && APP_ENV=local API_ORIGIN=http://127.0.0.1:18680 pnpm exec next start -p 13682
//   cd web/docs && APP_ENV=local pnpm exec next start -p 13681
//   make theme-flash
// WWW_URL, APP_URL and DOCS_URL change where it looks, THEME_FLASH_OUT where it saves the frames (the system's temp folder).
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

import { chromium } from "playwright";

const www = process.env.WWW_URL ?? "http://localhost:13680";
const app = process.env.APP_URL ?? "http://localhost:13682";
const docs = process.env.DOCS_URL ?? "http://localhost:13681";
const out = process.env.THEME_FLASH_OUT ?? join(tmpdir(), "theme-flash");
mkdirSync(out, { recursive: true });

// A seeded account with a workspace, signed in through the login page as a person would.
const seeded = JSON.parse(readFileSync(new URL("../app/lib/seeded-accounts.json", import.meta.url), "utf8"));
const owner = seeded.accounts.find((a) => a.holds.startsWith("Owner of"));

const pages = [
  { name: "www-home", url: `${www}/` },
  { name: "app-login", url: `${app}/login` },
  { name: "app-workspace", url: null, signedIn: true },
  { name: "docs-home", url: `${docs}/` },
  { name: "docs-page", url: `${docs}/get-started` },
];
const systems = ["dark", "light"];
// "none": a first visit, nothing stored. The others as the toggle stores them.
const stored = ["none", "system", "light", "dark"];
const cookieName = "harbinger-theme";

// Runs in the page before any of its own scripts: records the page's colors in every frame, from the first.
const recorder = () => {
  const frames = [];
  const violations = [];
  window.__themeFlash = { frames, violations };
  document.addEventListener("securitypolicyviolation", (e) =>
    violations.push(`${e.violatedDirective} ${e.blockedURI || "inline"}`),
  );
  const sample = () => {
    const html = document.documentElement;
    const body = document.body;
    const h = html ? getComputedStyle(html) : null;
    const b = body ? getComputedStyle(body) : null;
    frames.push({
      t: performance.timeOrigin + performance.now(),
      className: html ? html.className : "",
      scheme: h ? h.colorScheme : "",
      htmlBg: h ? h.backgroundColor : "",
      bodyBg: b ? b.backgroundColor : null,
      bodyFg: b ? b.color : null,
    });
  };
  const end = performance.now() + 2000;
  const tick = () => {
    sample();
    if (performance.now() < end) requestAnimationFrame(tick);
  };
  requestAnimationFrame(tick);
};

// Luminance of a CSS color, any syntax, as the browser draws it; null when transparent.
const luminanceIn = (color) => {
  const c = document.createElement("canvas");
  c.width = c.height = 1;
  const ctx = c.getContext("2d");
  ctx.fillStyle = "#000";
  ctx.fillStyle = color;
  ctx.fillRect(0, 0, 1, 1);
  const [r, g, b, a] = ctx.getImageData(0, 0, 1, 1).data;
  if (a === 0) return null;
  const lin = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
};

// What the page shows in a frame: the body's background, or the root's, or the canvas's own, by its color scheme.
async function themeOf(page, frame, system) {
  for (const color of [frame.bodyBg, frame.htmlBg]) {
    if (!color) continue;
    const l = await page.evaluate(luminanceIn, color);
    if (l !== null) return l < 0.2 ? "dark" : "light";
  }
  const schemes = frame.scheme.split(/\s+/);
  if (schemes.includes(system)) return system;
  return schemes.includes("dark") && !schemes.includes("light") ? "dark" : "light";
}

// The average luminance of a screenshot, measured in the browser: dark under 0.2.
async function screenshotTheme(page, png) {
  const l = await page.evaluate(
    async (src) => {
      const img = new Image();
      img.src = src;
      await img.decode();
      const c = document.createElement("canvas");
      c.width = img.width;
      c.height = img.height;
      const ctx = c.getContext("2d");
      ctx.drawImage(img, 0, 0);
      const d = ctx.getImageData(0, 0, c.width, c.height).data;
      let sum = 0;
      const lin = (v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
      for (let i = 0; i < d.length; i += 4) sum += 0.2126 * lin(d[i]) + 0.7152 * lin(d[i + 1]) + 0.0722 * lin(d[i + 2]);
      return sum / (d.length / 4);
    },
    `data:image/png;base64,${png.toString("base64")}`,
  );
  return l < 0.2 ? "dark" : "light";
}

const browser = await chromium.launch();

// Signs in through the login page, and keeps the session for the signed-in page.
async function signIn() {
  const context = await browser.newContext();
  const page = await context.newPage();
  await page.goto(`${app}/login`);
  await page.getByLabel("Email address").fill(owner.email);
  await page.getByLabel("Password").fill(owner.password);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL((u) => !u.pathname.startsWith("/login") && !u.pathname.startsWith("/home"));
  const url = page.url();
  const state = await context.storageState();
  await context.close();
  return { url, state };
}

async function measure({ page: target, system, choice, throttle, session }) {
  const context = await browser.newContext({
    colorScheme: system,
    storageState: target.signedIn ? session.state : undefined,
    viewport: { width: 1280, height: 800 },
  });
  const url = target.url ?? session.url;
  if (choice !== "none") {
    // As the toggle leaves it: the shared cookie, and the site's own localStorage.
    await context.addCookies([{ name: cookieName, value: choice, url }]);
    await context.addInitScript((c) => localStorage.setItem("theme", c), choice);
  }
  await context.addInitScript(recorder);
  const page = await context.newPage();
  const errors = [];
  page.on("console", (m) => {
    if (m.type() === "error" || m.type() === "warning") errors.push(m.text());
  });
  page.on("pageerror", (e) => errors.push(e.message));
  const cdp = await context.newCDPSession(page);
  if (throttle) await cdp.send("Emulation.setCPUThrottlingRate", { rate: 6 });
  // Every frame the compositor draws, from the navigation on, so the first painted one can be saved.
  const shots = [];
  cdp.on("Page.screencastFrame", (f) => {
    shots.push({ t: f.metadata.timestamp * 1000, data: f.data });
    cdp.send("Page.screencastFrameAck", { sessionId: f.sessionId }).catch(() => {});
  });
  await cdp.send("Page.startScreencast", { format: "png", everyNthFrame: 1 });
  await page.goto(url, { waitUntil: "load" });
  await page.waitForFunction(() => window.__themeFlash.frames.length > 0 && document.readyState === "complete");
  await page.waitForTimeout(throttle ? 2500 : 1200);
  await cdp.send("Page.stopScreencast");
  const { frames, violations } = await page.evaluate(() => window.__themeFlash);
  const expected = choice === "light" || choice === "dark" ? choice : system;
  const seen = [];
  for (const f of frames) seen.push(await themeOf(page, f, system));
  const first = seen[0];
  const wrong = seen.filter((s) => s !== expected).length;
  // The first frame the compositor drew of this document, not the blank page before it.
  const shot = shots.find((s) => s.t >= frames[0].t - 5) ?? shots.at(-1);
  const file = join(out, `${target.name}-${system}-${choice}${throttle ? "-throttled" : ""}.png`);
  let shotTheme = null;
  if (shot) {
    const png = Buffer.from(shot.data, "base64");
    writeFileSync(file, png);
    shotTheme = await screenshotTheme(page, png);
  }
  const hydration = errors.filter((e) => /hydrat|#418|#423|#425/i.test(e));
  await context.close();
  return {
    page: target.name,
    system,
    choice,
    throttle,
    expected,
    first,
    firstClass:
      frames[0].className
        .split(/\s+/)
        .filter((c) => c === "light" || c === "dark")
        .join(" ") || "-",
    wrongFrames: wrong,
    frames: frames.length,
    shotTheme,
    file: shot ? file : null,
    violations,
    hydration,
    ok:
      first === expected &&
      wrong === 0 &&
      (shotTheme === null || shotTheme === expected) &&
      !violations.length &&
      !hydration.length,
  };
}

// Choosing a theme with the toggle holds: after a reload its first frame is the choice, and it's stored.
async function toggleHolds(system) {
  const pick = system === "dark" ? "Light" : "Dark";
  const context = await browser.newContext({ colorScheme: system });
  await context.addInitScript(recorder);
  const page = await context.newPage();
  await page.goto(`${docs}/`);
  await page.getByRole("button", { name: /^Theme:/ }).click();
  await page.getByRole("menuitemradio", { name: pick }).click();
  await page.waitForFunction((c) => document.documentElement.classList.contains(c), pick.toLowerCase());
  await page.reload({ waitUntil: "load" });
  await page.waitForFunction(() => window.__themeFlash.frames.length > 0);
  const frame = await page.evaluate(() => window.__themeFlash.frames[0]);
  const first = await themeOf(page, frame, system);
  const kept = await page.evaluate(() => localStorage.getItem("theme"));
  const cookie = (await context.cookies()).find((c) => c.name === cookieName)?.value;
  await context.close();
  const want = pick.toLowerCase();
  return { system, picked: want, first, kept, cookie, ok: first === want && kept === want && cookie === want };
}

// With JavaScript off, no script can set the theme: what the page shows is the server's markup and the CSS alone,
// which must already be the stored choice, or the system's when there's none. Measured from a screenshot, in a
// separate page that can run scripts.
async function withoutScripts({ page: target, system, choice, session, helper }) {
  const url = target.url ?? session.url;
  const context = await browser.newContext({
    colorScheme: system,
    javaScriptEnabled: false,
    storageState: target.signedIn ? session.state : undefined,
    viewport: { width: 1280, height: 800 },
  });
  // Only the shared cookie: with scripts off, nothing reads localStorage.
  if (choice !== "none") await context.addCookies([{ name: cookieName, value: choice, url }]);
  const page = await context.newPage();
  await page.goto(url, { waitUntil: "load" });
  const png = await page.screenshot();
  await context.close();
  const file = join(out, `${target.name}-${system}-${choice}-noscript.png`);
  writeFileSync(file, png);
  const expected = choice === "light" || choice === "dark" ? choice : system;
  const shown = await screenshotTheme(helper, png);
  return { page: target.name, system, choice, expected, shown, file, ok: shown === expected };
}

const session = await signIn();
const helperContext = await browser.newContext();
const helper = await helperContext.newPage();
const scriptless = [];
for (const page of pages) {
  for (const system of systems) {
    for (const choice of stored) {
      const r = await withoutScripts({ page, system, choice, session, helper });
      scriptless.push(r);
      console.log(
        `${r.ok ? "ok  " : "FAIL"} ${r.page.padEnd(14)} system=${system.padEnd(5)} stored=${choice.padEnd(6)} no js shown=${r.shown}`,
      );
    }
  }
}
await helperContext.close();
const results = [];
for (const throttle of [false, true]) {
  for (const page of pages) {
    for (const system of systems) {
      for (const choice of stored) {
        const r = await measure({ page, system, choice, throttle, session });
        results.push(r);
        const mark = r.ok ? "ok  " : "FAIL";
        console.log(
          `${mark} ${r.page.padEnd(14)} system=${system.padEnd(5)} stored=${choice.padEnd(6)}${throttle ? " cpu/6" : "      "}` +
            ` first=${r.first} shot=${r.shotTheme ?? "-"} class=${r.firstClass} wrong=${r.wrongFrames}/${r.frames}` +
            (r.violations.length ? ` csp=${JSON.stringify(r.violations)}` : "") +
            (r.hydration.length ? ` hydration=${JSON.stringify(r.hydration)}` : ""),
        );
      }
    }
  }
}
const toggles = [];
for (const system of systems) {
  const t = await toggleHolds(system);
  toggles.push(t);
  console.log(
    `${t.ok ? "ok  " : "FAIL"} toggle on docs, system=${system}: picked ${t.picked}, first frame after reload ${t.first}, stored ${t.kept}, cookie ${t.cookie}`,
  );
}
await browser.close();
writeFileSync(join(out, "results.json"), JSON.stringify({ scriptless, results, toggles }, null, 2));
const failed = [...scriptless, ...results, ...toggles].filter((r) => !r.ok).length;
console.log(failed ? `${failed} failed` : "every first frame is the right theme");
process.exit(failed ? 1 : 0);
