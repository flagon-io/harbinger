import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { test } from "node:test";

// The loading states, checked against the pages they stand in for, from their source: a loading.tsx is drawn with the
// page's own parts and words, so these catch the two drifting apart without rendering either.

const app = join(import.meta.dirname, "..", "app");
const read = (...path: string[]) => readFileSync(join(app, ...path), "utf8");

function pagesUnder(dir: string): string[] {
  return readdirSync(join(app, dir), { recursive: true, encoding: "utf8" })
    .filter((f) => f.endsWith("page.tsx"))
    .map((f) => join(dir, f));
}

// Every signed-in page asks the API for what it shows: each has a loading state of its own, or its folder's nearest.
// A catch-all ([...missing]) only calls notFound(), asking nothing.
test("every signed-in page has a loading state", () => {
  const missing = ["(account)/settings", "(focused)", "[workspace]"].flatMap((root) =>
    pagesUnder(root).filter((page) => {
      if (page.includes("[...missing]")) return false;
      for (let dir = dirname(page); ; dir = dirname(dir)) {
        if (existsSync(join(app, dir, "loading.tsx"))) return false;
        if (dir === root) return true;
      }
    }),
  );
  assert.deepEqual(missing, []);
});

// A page's words are written once (its *-header.tsx, *-sections), for the page and its loading.tsx alike: whatever of
// them the loading state draws, the page draws too.
test("a settings loading state draws the words its page does", () => {
  const problems: string[] = [];
  for (const page of [...pagesUnder("(account)/settings"), ...pagesUnder("[workspace]/settings")]) {
    const loading = join(dirname(page), "loading.tsx");
    if (!existsSync(join(app, loading))) continue;
    const shared = [...read(loading).matchAll(/import \{([^}]+)\} from "\.\.?\/([^"/]+)"/g)]
      .filter(([, , from]) => /-(header|sections)$/.test(from))
      .flatMap(([, names]) => names.split(",").map((n) => n.trim()));
    for (const name of shared) {
      if (!new RegExp(`\\b${name}\\b`).test(read(page))) problems.push(`${relative(app, join(app, page))}: no ${name}`);
    }
  }
  assert.deepEqual(problems, []);
});

// A loading.tsx stands in for every page below it too, so one that draws a form's skeleton (from the form's own file,
// a client module) would ship that form's JavaScript to all of them: those stand beside their one page, in a group.
test("a loading state drawn from a client module covers only its own page", () => {
  const problems: string[] = [];
  for (const root of ["(account)/settings", "[workspace]"]) {
    const loadings = readdirSync(join(app, root), { recursive: true, encoding: "utf8" })
      .filter((f) => f.endsWith("loading.tsx"))
      .map((f) => join(root, f));
    for (const loading of loadings) {
      const dir = dirname(loading);
      const client = [...read(loading).matchAll(/from "(\.\.?\/[^"]+)"/g)].some(([, from]) => {
        const file = [".tsx", ".ts"].map((ext) => join(app, dir, from + ext)).find((p) => existsSync(p));
        return file !== undefined && /^["']use client["']/.test(readFileSync(file, "utf8"));
      });
      const below = pagesUnder(dir).filter((page) => dirname(page) !== dir);
      if (client && below.length > 0) problems.push(`${loading}: covers ${below.join(", ")}`);
    }
  }
  assert.deepEqual(problems, []);
});

// The facts a skeleton names (FactsSkeleton's terms) are the page's, in its order.
for (const dir of [
  "(account)/settings/applications/[authorizedAppId]",
  "(account)/settings/sessions/[sessionId]",
  "(account)/settings/tokens/[tokenId]",
  "[workspace]/settings/access-tokens/[accessTokenId]",
]) {
  test(`${dir}'s skeleton names the page's facts, in order`, () => {
    const terms = /terms=\{\[([^\]]+)\]\}/.exec(read(dir, "loading.tsx"))?.[1] ?? "";
    const named = [...terms.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    const page = read(dir, "page.tsx");
    const shown = [...page.matchAll(/\[\s*"([^"]+)",/g)].map((m) => m[1]);
    assert.ok(named.length > 0, "no terms found in loading.tsx");
    assert.deepEqual(named, shown);
  });
}

// What a form's skeleton says is what the form says: the field's words, kept in one constant both draw. A skeleton
// sits beside its form (form-skeleton.tsx), which takes the words from it, or from lib/ when other forms say them
// too; or in the form's file, for one that only the form's own page draws.
for (const [file, skeleton, words] of [
  ["(account)/settings/name-form.tsx", "NameFormSkeleton", "description"],
  ["(account)/settings/security/password-form.tsx", "PasswordFormSkeleton", "PASSWORD_RULE"],
  ["(account)/settings/avatar-editor.tsx", "AvatarEditorSkeleton", "hint"],
  ["(focused)/new/new-workspace-form.tsx", "NewWorkspaceFormSkeleton", "slugHint"],
] as const) {
  test(`${skeleton} draws the words its form does`, () => {
    const beside = file.replace(/\.tsx$/, "-skeleton.tsx");
    const sources = existsSync(join(app, beside)) ? [read(beside), read(file)] : [read(file)];
    const drawn = new RegExp(`[{=]\\s*${words}\\b`, "g");
    const uses = sources.flatMap((source) => source.match(drawn) ?? []);
    assert.ok(
      sources.some((source) => source.includes(`function ${skeleton}`)),
      `neither ${file} nor ${beside} has ${skeleton}`,
    );
    assert.ok(uses.length >= 2, `${words} is drawn ${uses.length} time(s): the form and its skeleton should share it`);
    if (sources.length === 2) {
      // Both from one place: the skeleton beside the form, or a module in lib/ that the skeleton imports too.
      const from = new RegExp(`import \\{[^}]*\\b${words}\\b[^}]*\\} from "(\\./[^"]+-skeleton|@/lib/[^"]+)"`);
      assert.match(sources[1], from);
      if (!/-skeleton"$/.test(from.exec(sources[1])?.[0] ?? "")) assert.match(sources[0], from);
    }
  });
}
