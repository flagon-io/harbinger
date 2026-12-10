// The tokens' contrast, checked from each brand's file (themes/) itself, so a change to a token can't quietly fall
// under WCAG AA: 4.5:1 for text, 3:1 for a control's edge and its focus indicator. Each pair is checked in both themes
// of every brand, on every surface it sits on (the page, a card, a popover, the sidebar), with a translucent color
// composited over the surface first, as the browser draws it.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { markColors, pageColors } from "../lib/brand.ts";
import { brands } from "../lib/brands.ts";

const css = readFileSync(new URL("./globals.css", import.meta.url), "utf8");

type RGB = [number, number, number];
type Color = { rgb: RGB; alpha: number };

// The body of the block that opens at `opener`, without the blocks nested in it.
function block(source: string, opener: string): string {
  const start = source.indexOf(opener);
  assert.notEqual(start, -1, `no ${opener}`);
  let depth = 0;
  let body = "";
  for (let i = start + opener.length; i < source.length; i++) {
    const c = source[i];
    if (c === "{") depth++;
    else if (c === "}") {
      if (depth === 0) return body;
      depth--;
    } else if (depth === 0) body += c;
  }
  throw new Error(`${opener} never closes`);
}

// oklch(L C H) or oklch(L C H / A%) to gamma-encoded sRGB, clipped to its gamut as the browser shows it.
function oklch(value: string): Color {
  const m = /^oklch\(\s*([\d.]+)\s+([\d.]+)\s+([\d.]+)\s*(?:\/\s*([\d.]+)%)?\s*\)$/.exec(value.trim());
  assert.ok(m, `not an oklch color: ${value}`);
  const [L, C, H] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const h = (H * Math.PI) / 180;
  const a = C * Math.cos(h);
  const b = C * Math.sin(h);
  const l = (L + 0.3963377774 * a + 0.2158037573 * b) ** 3;
  const mm = (L - 0.1055613458 * a - 0.0638541728 * b) ** 3;
  const s = (L - 0.0894841775 * a - 1.291485548 * b) ** 3;
  const linear: RGB = [
    4.0767416621 * l - 3.3077115913 * mm + 0.2309699292 * s,
    -1.2684380046 * l + 2.6097574011 * mm - 0.3413193965 * s,
    -0.0041960863 * l - 0.7034186147 * mm + 1.707614701 * s,
  ];
  const encode = (v: number) => {
    const c = Math.min(1, Math.max(0, v));
    return c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055;
  };
  return { rgb: linear.map(encode) as RGB, alpha: m[4] === undefined ? 1 : Number(m[4]) / 100 };
}

function hex(value: string): Color {
  const n = value.replace("#", "");
  return { rgb: [0, 2, 4].map((i) => parseInt(n.slice(i, i + 2), 16) / 255) as RGB, alpha: 1 };
}

// A color drawn over an opaque one, as the browser blends them: in gamma-encoded sRGB.
function over(top: Color, under: RGB, opacity = 1): RGB {
  const a = top.alpha * opacity;
  return top.rgb.map((v, i) => v * a + under[i] * (1 - a)) as RGB;
}

function luminance([r, g, b]: RGB): number {
  const lin = (v: number) => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b);
}

function contrast(a: RGB, b: RGB): number {
  const [x, y] = [luminance(a), luminance(b)];
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}

function tokens(body: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of body.matchAll(/(--[\w-]+):\s*([^;]+);/g)) out.set(m[1], m[2].trim());
  return out;
}

// A brand's two themes, from its file. Dark mode redefines some tokens; the rest keep their light values.
function brandThemes(brand: string) {
  const source = readFileSync(new URL(`../themes/${brand}.css`, import.meta.url), "utf8");
  const light = tokens(block(source, `[data-brand="${brand}"] {`));
  return { light, dark: new Map([...light, ...tokens(block(source, "@variant dark {"))]) };
}

// Flare's, which the tests of its own colors below name; and every brand's, each pairing checked in both themes.
const themes = brandThemes("flare");
const everyTheme = Object.fromEntries(
  brands.flatMap((brand) => {
    const { light, dark } = brandThemes(brand);
    return [
      [`${brand} light`, light],
      [`${brand} dark`, dark],
    ];
  }),
);

function color(theme: Map<string, string>, name: string): Color {
  const value = theme.get(name);
  assert.ok(value, `no ${name}`);
  return oklch(value);
}

// The surfaces a control or text sits on.
const surfaces = ["--background", "--card", "--popover", "--sidebar"];

for (const [name, theme] of Object.entries(everyTheme)) {
  const surface = (token: string) => {
    const c = color(theme, token);
    assert.equal(c.alpha, 1, `${token} is a surface, so it's opaque`);
    return c.rgb;
  };
  const check = (label: string, ratio: number, min: number) =>
    assert.ok(ratio >= min, `${name}: ${label} is ${ratio.toFixed(2)}:1, under ${min}:1`);

  test(`${name}: the focus ring, drawn at half strength, is 3:1 on every surface`, () => {
    for (const s of surfaces) {
      const bg = surface(s);
      check(`ring/50 on ${s}`, contrast(over(color(theme, "--ring"), bg, 0.5), bg), 3);
    }
    const sidebar = surface("--sidebar");
    check("sidebar-ring/50 on --sidebar", contrast(over(color(theme, "--sidebar-ring"), sidebar, 0.5), sidebar), 3);
  });

  test(`${name}: an input's border is 3:1 on every surface`, () => {
    for (const s of surfaces) {
      const bg = surface(s);
      check(`input on ${s}`, contrast(over(color(theme, "--input"), bg), bg), 3);
    }
  });

  test(`${name}: the brand's text is 4.5:1, on its own color and on its tint`, () => {
    check("brand-foreground on brand", contrast(color(theme, "--brand-foreground").rgb, surface("--brand")), 4.5);
    for (const s of [...surfaces, "--brand-tint"]) {
      check(`brand on ${s}`, contrast(color(theme, "--brand").rgb, surface(s)), 4.5);
    }
  });

  // shadcn draws destructive text on its own tint (a badge's and a ghost button's bg-destructive/10, /20 in dark mode)
  // and at 90% and 80% (an alert's description, an attachment's error), and white on it (a destructive button).
  test(`${name}: destructive text is 4.5:1 on every surface, on its tint and at the strengths shadcn draws it`, () => {
    const destructive = color(theme, "--destructive");
    for (const s of surfaces) {
      const bg = surface(s);
      check(`destructive on ${s}`, contrast(destructive.rgb, bg), 4.5);
      check(`destructive/90 on ${s}`, contrast(over(destructive, bg, 0.9), bg), 4.5);
      check(`destructive/80 on ${s}`, contrast(over(destructive, bg, 0.8), bg), 4.5);
      const tint = over(destructive, bg, name.endsWith("dark") ? 0.2 : 0.1);
      check(`destructive on its tint over ${s}`, contrast(destructive.rgb, tint), 4.5);
    }
    if (name.endsWith("light")) {
      check("white on destructive", contrast([1, 1, 1], destructive.rgb), 4.5);
    }
  });

  test(`${name}: text and muted text are 4.5:1 on every surface`, () => {
    for (const s of [...surfaces, "--muted"]) {
      check(`foreground on ${s}`, contrast(color(theme, "--foreground").rgb, surface(s)), 4.5);
      check(`muted-foreground on ${s}`, contrast(color(theme, "--muted-foreground").rgb, surface(s)), 4.5);
    }
  });

  // Each filled color and the text on it: the main button, the sidebar's, the band, the agents', success's and
  // warning's.
  test(`${name}: the text on each filled color is 4.5:1`, () => {
    for (const fill of ["--primary", "--sidebar-primary", "--band", "--agent", "--success", "--warning"]) {
      check(`${fill}-foreground on ${fill}`, contrast(color(theme, `${fill}-foreground`).rgb, surface(fill)), 4.5);
    }
  });

  test(`${name}: the agents' color, success, warning and danger are 4.5:1 as text on every surface`, () => {
    for (const token of ["--agent", "--success", "--warning", "--destructive"]) {
      for (const s of surfaces) check(`${token} on ${s}`, contrast(color(theme, token).rgb, surface(s)), 4.5);
    }
  });

  // A status's dot (the sidebars' Status row) is a graphic: success, warning or danger solid, or the hollow ring of
  // muted text while unknown, each 3:1 on the sidebar and the page, and on the sidebar's row as it's hovered.
  test(`${name}: a status's dot is 3:1 on the sidebar, its hovered row and the page`, () => {
    for (const token of ["--success", "--warning", "--destructive", "--muted-foreground"]) {
      for (const s of ["--sidebar", "--sidebar-accent", "--background"]) {
        check(`${token} dot on ${s}`, contrast(color(theme, token).rgb, surface(s)), 3);
      }
    }
  });

  // Each status reads apart from the others at a glance: success, warning and danger far apart in hue.
  test(`${name}: success, warning and danger are far apart in hue`, () => {
    const hue = (token: string) => Number(theme.get(token)!.match(/oklch\(\s*[\d.]+\s+[\d.]+\s+([\d.]+)/)![1]);
    const statuses = ["--success", "--warning", "--destructive"];
    for (const [i, a] of statuses.entries()) {
      for (const b of statuses.slice(i + 1)) {
        const apart = Math.abs(hue(a) - hue(b));
        assert.ok(Math.min(apart, 360 - apart) >= 30, `${a} and ${b} are ${apart.toFixed(0)}° apart`);
      }
    }
  });

  // A danger button or badge is solid (globals.css's rule), its foreground on it; a menu's danger item, focused, is
  // danger's text on its own tint, destructive/10 (destructive/20 in dark mode), over the popover.
  test(`${name}: danger's text is 4.5:1, solid and on a menu's tint`, () => {
    check(
      "destructive-foreground on destructive",
      contrast(color(theme, "--destructive-foreground").rgb, surface("--destructive")),
      4.5,
    );
    const hover = over(color(theme, "--foreground"), surface("--destructive"), 0.15);
    check(
      "destructive-foreground on a hovered destructive",
      contrast(color(theme, "--destructive-foreground").rgb, hover),
      4.5,
    );
    const tint = over(color(theme, "--destructive"), surface("--popover"), name.endsWith("dark") ? 0.2 : 0.1);
    check("destructive on its tint over --popover", contrast(color(theme, "--destructive").rgb, tint), 4.5);
  });

  // The mark is a graphic, the brand's color in every header and lockup: 3:1, the threshold for graphical objects, on
  // every surface a header or the sidebar puts it on.
  test(`${name}: the mark is 3:1 on every surface`, () => {
    for (const s of surfaces) check(`mark on ${s}`, contrast(color(theme, "--mark").rgb, surface(s)), 3);
  });

  test(`${name}: every chart color is 3:1 on the page and a card`, () => {
    for (let i = 1; i <= 5; i++) {
      for (const s of ["--background", "--card"]) {
        check(`chart-${i} on ${s}`, contrast(color(theme, `--chart-${i}`).rgb, surface(s)), 3);
      }
    }
  });

  // Danger never looks like the brand: far apart in hue, so neither is ever read as the other.
  test(`${name}: danger's hue is far from the brand's`, () => {
    const hue = (token: string) => Number(theme.get(token)!.match(/oklch\(\s*[\d.]+\s+[\d.]+\s+([\d.]+)/)![1]);
    const apart = Math.abs(hue("--destructive") - hue("--brand"));
    assert.ok(Math.min(apart, 360 - apart) >= 60, `danger and the brand are ${apart.toFixed(0)}° apart`);
  });
}

// globals.css makes a danger button and badge solid by matching the tint's class shadcn gives them: still there?
test("shadcn's danger button and badge still carry the class the solid rule matches", () => {
  assert.ok(css.includes(':is([data-slot="button"], [data-slot="badge"]).bg-destructive\\/10 {'));
  for (const file of ["button", "badge"]) {
    const source = readFileSync(new URL(`../components/ui/${file}.tsx`, import.meta.url), "utf8");
    assert.match(source, /destructive:\s*"bg-destructive\/10 /, `${file}.tsx's destructive variant`);
  }
});

// Every button's shape is the brand's, shaped only where the browser can (corner-shape, so the focus ring follows it,
// never clip-path, which would cut the ring off), the brand's fallback everywhere else; a louder button (cta) sets
// the same variables on itself.
test("a button's shape comes from the brand, shaped only where the browser can, and never clipped", () => {
  const rule = (selector: string) => {
    const m = new RegExp(`\\n {0,2}${selector.replace(/[.\\/[\]()]/g, "\\$&")} \\{([^}]*)\\}`).exec(css);
    assert.ok(m, `globals.css has no ${selector}`);
    return m[1];
  };
  assert.match(rule(".group\\/button"), /border-radius: var\(--control-radius\);/);
  assert.match(
    css,
    /@supports \(corner-shape: bevel\) \{\n {2}\.group\\\/button \{\n {4}border-radius: var\(--control-shape\);\n {4}corner-shape: var\(--control-corner-shape\);/,
  );
  assert.doesNotMatch(css, /\.group\\\/button[^{]*\{[^}]*clip-path/);
  const cta = /@utility cta \{([^}]*)\}/.exec(css)?.[1] ?? "";
  for (const v of ["shape", "case", "tracking"]) assert.match(cta, new RegExp(`--control-${v}: var\\(--cta-${v}\\);`));
});

test("flare's buttons cut two corners, the marketing site's deeper, and are square where they can't", () => {
  const flare = readFileSync(new URL("../themes/flare.css", import.meta.url), "utf8");
  assert.match(flare, /--control-radius: 0;/);
  assert.match(flare, /--control-corner-shape: bevel;/);
  const cut = (token: string) => {
    // The top-left and bottom-right corners, beveled as deep as they're wide: a 45° cut each, the sides left straight.
    const m = new RegExp(`${token}: ([\\d.]+)em 0 \\1em 0;`).exec(flare);
    assert.ok(m, `${token} cuts two opposite corners alike, at 45°`);
    const depth = Number(m[1]);
    assert.ok(depth < 1, `${token} cuts a corner, not a side`);
    return depth;
  };
  assert.ok(cut("--control-shape") < cut("--cta-shape"), "the app's cut is slighter than the marketing site's");
  assert.match(flare, /--control-case: none;/, "the app's labels are in sentence case");
  assert.match(flare, /--cta-case: uppercase;/, "the marketing site's are in capitals");
});

// A call to action stands on its edge: a hard copy of its shape, offset down and to the left, that the button sinks
// onto when hovered and pressed. Drawn as a box-shadow, which follows a cut corner (and is square where a corner
// can't be cut), takes no space, and keeps Tailwind's ring layers, so the focus ring still shows over it.
test("a call to action's edge is a hard, unblurred box-shadow it sinks onto, under its focus ring", () => {
  // Each selector's first rule (reduced motion's comes later, and sets only its transition).
  const rules = [...css.matchAll(/\n *(\.group\\\/button\.cta[^{\n]*) \{([^}]*)\}/g)];
  const at = (selector: string) => {
    const rule = rules.find((m) => m[1] === selector);
    assert.ok(rule, `globals.css has no ${selector}`);
    return rule[2];
  };
  const ring = /box-shadow:\s*var\(--tw-ring-offset-shadow, 0 0 #0000\),\s*var\(--tw-ring-shadow, 0 0 #0000\)/;
  const offset = "round\\(var\\(--cta-offset\\), 1px\\)";
  const half = "round\\(calc\\(0\\.5 \\* var\\(--cta-offset\\)\\), 1px\\)";

  const rest = at(".group\\/button.cta");
  assert.match(rest, ring, "the ring is drawn first, over the edge");
  // Two lengths and a color, so no blur and no spread: down and to the left, a whole pixel each way.
  assert.match(
    rest,
    new RegExp(`round\\(calc\\(-1 \\* var\\(--cta-offset\\)\\), 1px\\) ${offset} var\\(--cta-edge\\);`),
  );
  assert.match(rest, /translate: 0 0;/, "at rest it hasn't moved, whatever shadcn's press says");

  const hover = at(".group\\/button.cta:hover");
  assert.match(hover, ring);
  assert.match(hover, new RegExp(`translate: calc\\(-1 \\* ${half}\\) ${half};`), "hovered, it sinks halfway");
  assert.match(
    hover,
    new RegExp(`calc\\(${half} - ${offset}\\)\\s+calc\\(${offset} - ${half}\\) var\\(--cta-edge\\);`),
  );

  const pressed = at(".group\\/button.cta:active:not([aria-haspopup])");
  assert.match(pressed, ring);
  assert.match(pressed, /,\s*0 0 var\(--cta-edge\);/, "pressed, the edge is gone under it");
  assert.match(pressed, new RegExp(`translate: round\\(calc\\(-1 \\* var\\(--cta-offset\\)\\), 1px\\) ${offset};`));

  const disabled = at('.group\\/button.cta:is(:disabled, [aria-disabled="true"], [data-disabled])');
  assert.match(disabled, ring);
  assert.doesNotMatch(disabled, /--cta-edge/, "disabled, it has no edge");
  assert.match(disabled, /translate: 0 0;/);

  assert.match(
    css,
    /@media \(hover: hover\) \{\n {2}\.group\\\/button\.cta:hover \{/,
    "only a pointer that hovers sinks it",
  );
  assert.match(
    css,
    /@media \(prefers-reduced-motion: reduce\) \{\n {2}\.group\\\/button\.cta \{\n {4}transition-property: color, background-color, border-color;/,
    "with reduced motion, it moves without animating",
  );
  for (const [, , body] of rules) assert.doesNotMatch(body, /margin|padding|inset|position/, "the edge takes no space");
});

test("flare's calls to action stand on an edge of about 4 pixels, the app's buttons on none", () => {
  const flare = readFileSync(new URL("../themes/flare.css", import.meta.url), "utf8");
  const m = /--cta-offset: ([\d.]+)em;/.exec(flare);
  assert.ok(m, "the edge is measured in the button's text, like the cut");
  // A call to action's label is 14 pixels (text-sm): bold, not a cartoon's.
  const px = Math.round(Number(m[1]) * 14);
  assert.ok(px >= 3 && px <= 4, `the edge is ${px}px`);
  assert.doesNotMatch(css, /\n\.group\\\/button(?!\.cta)[^{]*\{[^}]*box-shadow/, "only a call to action has an edge");
  // The signal's edge against the page it stands on, 3:1 as a control's edge is, in both themes.
  for (const theme of ["light", "dark"] as const) {
    const t = themes[theme];
    const ratio = contrast(color(t, "--cta-edge").rgb, color(t, "--background").rgb);
    assert.ok(ratio >= 3, `${theme}: the signal's edge is ${ratio.toFixed(2)}:1 on the page`);
  }
});

// A field's corners and a badge's are the brand's, matched by their data-slot, as shadcn gives them the same step of
// --radius as its popovers and menus; a one-time code's slots take it only on the row's outer corners.
test("a field's and a badge's corners come from the brand", () => {
  const fields = /:is\(([^)]*)\) \{\n {2}border-radius: var\(--field-radius\);\n\}/.exec(css);
  assert.ok(fields, "globals.css rounds fields by --field-radius");
  for (const slot of ["input", "textarea", "select-trigger", "native-select", "input-group", "combobox-chips"]) {
    assert.ok(fields[1].includes(`[data-slot="${slot}"]`), `a ${slot} is a field`);
  }
  assert.match(
    css,
    /\[data-slot="input-otp-slot"\]:first-child \{\n {2}border-top-left-radius: var\(--field-radius\);/,
  );
  assert.match(
    css,
    /\[data-slot="input-otp-slot"\]:last-child \{\n {2}border-top-right-radius: var\(--field-radius\);/,
  );
  assert.match(css, /\[data-slot="badge"\] \{\n {2}border-radius: var\(--badge-radius\);\n\}/);
});

// Flare matches its cut buttons: square fields and badges, and a small round on what holds them.
test("flare's fields and badges are square, and its cards, popovers, dialogs and menus slightly rounded", () => {
  assert.equal(themes.light.get("--field-radius"), "0");
  assert.equal(themes.light.get("--badge-radius"), "0");
  const radius = /^([\d.]+)rem$/.exec(themes.light.get("--radius") ?? "");
  assert.ok(radius, "--radius is in rem");
  // A card or dialog (rounded-xl, × 1.4) about 8 pixels; a popover or menu (rounded-md, × 0.8) still visibly round.
  const px = Number(radius[1]) * 16;
  assert.ok(px * 1.4 >= 6 && px * 1.4 <= 10, `a card's corner is ${px * 1.4}px`);
  assert.ok(px * 0.8 >= 4, `a menu's corner is ${px * 0.8}px`);
});

// The band is the one fill that ignores the theme: Acid with void text, in light mode too.
test("the band is the same Acid, with void text, in both themes", () => {
  assert.equal(themes.light.get("--band"), themes.dark.get("--band"));
  assert.equal(themes.light.get("--band-foreground"), themes.dark.get("--band-foreground"));
  assert.equal(themes.light.get("--band"), themes.dark.get("--brand"), "the band is the dark theme's signal");
  assert.equal(themes.light.get("--band-foreground"), themes.light.get("--foreground"), "the band's text is void");
});

// The brand's colors, as the design names them: a change to one is a change to the brand, made on purpose here too.
test("the signal and the mark are Acid, its deep shade in light, and the grounds are bone and void", () => {
  const hexOf = (theme: Map<string, string>, token: string) =>
    "#" +
    color(theme, token)
      .rgb.map((v) =>
        Math.round(v * 255)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("");
  const want = {
    light: {
      "--background": "#f4f0e8",
      "--card": "#ffffff",
      "--foreground": "#0b0a0c",
      "--brand": "#4e7300",
      "--mark": "#4e7300",
    },
    dark: {
      "--background": "#0b0a0c",
      "--card": "#171518",
      "--foreground": "#ece6da",
      "--brand": "#c6ff3d",
      "--mark": "#c6ff3d",
    },
  };
  for (const [name, tokens] of Object.entries(want)) {
    for (const [token, hex] of Object.entries(tokens)) {
      assert.equal(hexOf(themes[name as keyof typeof themes], token), hex, `${name} ${token}`);
    }
  }
});

// The page's colors drawn outside the CSS (the manifest, theme-color) are the tokens', in hex.
test("brand.ts's page colors are the background tokens", () => {
  const hexOf = (c: Color) =>
    "#" +
    c.rgb
      .map((v) =>
        Math.round(v * 255)
          .toString(16)
          .padStart(2, "0"),
      )
      .join("");
  for (const name of ["light", "dark"] as const) {
    const theme = themes[name];
    assert.equal(pageColors[name], hexOf(color(theme, "--background")), `${name} page`);
  }
});

// The app icon's mark is a graphic on its tile: at least 3:1, and in fact far more.
test("the app icon's mark stands out from its tile", () => {
  const rgbOf = (hex: string) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255) as RGB;
  const ratio = contrast(rgbOf(markColors.mark), rgbOf(markColors.tile));
  assert.ok(ratio >= 3, `the mark on its tile is ${ratio.toFixed(2)}:1, under 3:1`);
});

// Code's colors: every foreground color the highlighter's themes emit (a token that brings its own background is
// left to it), after globals.css's replacements, on every surface code sits on. The themes are the ones shadcn's
// highlighter loads, read from it, so a theme it changes to is checked too; the docs' code uses the same two.
const highlighter = readFileSync(new URL("../lib/highlighter.tsx", import.meta.url), "utf8");
const codeThemes = /themes:\s*\{\s*light:\s*"([\w-]+)",\s*dark:\s*"([\w-]+)"\s*\}/.exec(highlighter);
assert.ok(codeThemes, "highlighter.tsx names no light and dark theme");

const replacements = new Map<string, string>();
for (const m of css.matchAll(
  /\[style\*="--shiki-(light|dark):(#[0-9a-f]{6})" i\][^{]*\{\s*--shiki-\1:\s*(#[0-9a-f]{6}) !important;/gi,
)) {
  replacements.set(`${m[1]}:${m[2].toLowerCase()}`, m[3].toLowerCase());
}

for (const [name, codeTheme] of [
  ["light", codeThemes[1]],
  ["dark", codeThemes[2]],
] as const) {
  test(`${name}: code's colors (${codeTheme}) are 4.5:1 on every surface code sits on`, async () => {
    const theme = themes[name];
    const { default: shiki } = await import(`shiki/themes/${codeTheme}.mjs`);
    const colors = new Set<string>([shiki.colors["editor.foreground"].toLowerCase()]);
    for (const rule of shiki.tokenColors) {
      if (rule.settings?.foreground && !rule.settings.background) colors.add(rule.settings.foreground.toLowerCase());
    }
    // A code block sits on the page or a card; in dark mode shadcn's fills it with input/30 too.
    const bgs: [string, RGB][] = [];
    for (const s of ["--background", "--card"]) {
      const bg = color(theme, s).rgb;
      bgs.push([s, bg]);
      if (name === "dark") bgs.push([`input/30 on ${s}`, over(color(theme, "--input"), bg, 0.3)]);
    }
    for (const c of colors) {
      const shown = replacements.get(`${name}:${c}`) ?? c;
      for (const [label, bg] of bgs) {
        const ratio = contrast(hex(shown).rgb, bg);
        assert.ok(ratio >= 4.5, `${name}: ${c} as ${shown} on ${label} is ${ratio.toFixed(2)}:1, under 4.5:1`);
      }
    }
  });
}
