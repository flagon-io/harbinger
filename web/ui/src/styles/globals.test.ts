// The tokens' contrast, checked from each brand's file (themes/) itself, so a change to a token can't quietly fall
// under WCAG AA: 4.5:1 for text, 3:1 for a control's edge and its focus indicator. Each pair is checked in both themes
// of every brand, on every surface it sits on (the page, a card, a popover, the sidebar), with a translucent color
// composited over the surface first, as the browser draws it.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { markColors, pageColors } from "../lib/brand.ts";
import { brands } from "../lib/brands.ts";
import { syntaxRoles, syntaxTheme } from "../lib/syntax.ts";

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

  // Each filled color and the text on it: the main button, the sidebar's, the agents', success's and warning's.
  test(`${name}: the text on each filled color is 4.5:1`, () => {
    for (const fill of ["--primary", "--sidebar-primary", "--agent", "--success", "--warning"]) {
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

  // Danger's foreground on danger itself, where a part of ours fills with it; a menu's danger item, focused, is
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

// The brand's colors, as the design names them: a change to one is a change to the brand, made on purpose here too.
// shadcn's neutral grounds and text, and the brand's green, Acid, as the primary color, the signal and the mark: its
// deep shade in light (Acid itself is about 1.2:1 on white), Acid in dark.
test("the primary, the signal and the mark are Acid, its deep shade in light, on shadcn's neutral grounds", () => {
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
      "--background": "#ffffff",
      "--card": "#ffffff",
      "--foreground": "#0a0a0a",
      "--primary": "#4e7300",
      "--brand": "#4e7300",
      "--mark": "#4e7300",
    },
    dark: {
      "--background": "#0a0a0a",
      "--card": "#171717",
      "--foreground": "#fafafa",
      "--primary": "#c6ff3d",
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

// shadcn's corners: --radius is the step every component's corners are drawn from.
test("flare's corners are shadcn's", () => {
  assert.equal(themes.light.get("--radius"), "0.625rem");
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

// Code's colors (lib/syntax): each role a token of the brand's, 4.5:1 on a code block's ground, the card, in both
// themes of every brand. The signal is one role, and it's the brand's own color; the others are greys, so code says
// the brand once, as everything else does.
test("code's theme colors every role it names with a token of the brand's", () => {
  const roles = new Set<string>(syntaxRoles);
  const used = new Set(
    [syntaxTheme.fg, ...(syntaxTheme.tokenColors ?? []).map((r) => r.settings.foreground)].map((c) => {
      const m = /^var\(--syntax-([a-z]+)\)$/.exec(c ?? "");
      assert.ok(m, `code's theme writes ${c}, not one of its roles`);
      return m[1];
    }),
  );
  assert.deepEqual([...used].sort(), [...roles].sort(), "the theme uses every role, and only those");
  for (const role of roles) {
    assert.match(css, new RegExp(`--color-syntax-${role}: var\\(--syntax-${role}\\);`), `text-syntax-${role}`);
  }
});

for (const [name, theme] of Object.entries(everyTheme)) {
  // A code block sits on a card, or, as shadcn draws its own, on the muted fill.
  test(`${name}: code's colors are 4.5:1 on a code block's ground`, () => {
    for (const role of syntaxRoles) {
      for (const ground of ["--card", "--muted"]) {
        const ratio = contrast(color(theme, `--syntax-${role}`).rgb, color(theme, ground).rgb);
        assert.ok(ratio >= 4.5, `${name}: --syntax-${role} on ${ground} is ${ratio.toFixed(2)}:1, under 4.5:1`);
      }
    }
  });

  test(`${name}: code's signal is the brand's color, and its other roles are greys`, () => {
    assert.equal(theme.get("--syntax-signal"), theme.get("--brand"));
    for (const role of syntaxRoles.filter((r) => r !== "signal")) {
      const chroma = Number(/oklch\(\s*[\d.]+\s+([\d.]+)/.exec(theme.get(`--syntax-${role}`) ?? "")?.[1]);
      assert.ok(chroma < 0.03, `--syntax-${role} is a grey, not a second accent`);
    }
  });
}
