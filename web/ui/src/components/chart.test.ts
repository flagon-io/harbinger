// Our ChartContainer, rendered on the server as a page is: its series' colors are on the container's style attribute,
// which the Content-Security-Policy allows, and there's no style element, which it would refuse without a nonce.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToString } from "react-dom/server";

import "../testing/tsx.ts";

const { ChartContainer, chartColorVariables } = await import("./chart.tsx");

const config = {
  visits: { label: "Visits", color: "var(--chart-1)" },
  signups: { label: "Sign-ups", theme: { light: "oklch(0.5 0.1 30)", dark: "oklch(0.8 0.1 30)" } },
  total: { label: "Total" },
};

test("a series' color is a variable of its own, a light and a dark one through light-dark()", () => {
  assert.deepEqual(chartColorVariables(config), {
    "--color-visits": "var(--chart-1)",
    "--color-signups": "light-dark(oklch(0.5 0.1 30), oklch(0.8 0.1 30))",
  });
});

test("the container carries the colors on its style attribute and writes no style element", () => {
  const html = renderToString(
    createElement(ChartContainer, { config, style: { minHeight: 200 }, children: createElement("div") }),
  );
  assert.doesNotMatch(html, /<style\b/);
  const container = html.match(/<div[^>]*data-slot="chart"[^>]*>/)?.[0] ?? "";
  assert.match(container, /--color-visits:var\(--chart-1\)/);
  assert.match(container, /--color-signups:light-dark\(oklch\(0.5 0.1 30\), oklch\(0.8 0.1 30\)\)/);
  assert.match(container, /min-height:200px/);
});
