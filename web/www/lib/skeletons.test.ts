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
test("every signed-in page has a loading state", () => {
  const missing = ["settings", "[workspace]"].flatMap((root) =>
    pagesUnder(root).filter((page) => {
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
  for (const page of pagesUnder("settings")) {
    const loading = join(dirname(page), "loading.tsx");
    if (!existsSync(join(app, loading))) continue;
    const shared = [...read(loading).matchAll(/import \{([^}]+)\} from "\.\/([^"/]+)"/g)]
      .filter(([, , from]) => /-(header|sections)$/.test(from))
      .flatMap(([, names]) => names.split(",").map((n) => n.trim()));
    for (const name of shared) {
      if (!new RegExp(`\\b${name}\\b`).test(read(page))) problems.push(`${relative(app, join(app, page))}: no ${name}`);
    }
  }
  assert.deepEqual(problems, []);
});

// The facts a skeleton names (FactsSkeleton's terms) are the page's, in its order.
for (const dir of ["settings/sessions/[sessionId]", "settings/tokens/[tokenId]"]) {
  test(`${dir}'s skeleton names the page's facts, in order`, () => {
    const terms = /terms=\{\[([^\]]+)\]\}/.exec(read(dir, "loading.tsx"))?.[1] ?? "";
    const named = [...terms.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    const page = read(dir, "page.tsx");
    const shown = [...page.matchAll(/\[\s*"([^"]+)",/g)].map((m) => m[1]);
    assert.ok(named.length > 0, "no terms found in loading.tsx");
    assert.deepEqual(named, shown);
  });
}

// What a form's skeleton says is what the form says: the field's words, kept in one constant both draw.
for (const [file, skeleton, words] of [
  ["settings/name-form.tsx", "NameFormSkeleton", "description"],
  ["settings/security/password-form.tsx", "PasswordFormSkeleton", "newPasswordHint"],
  ["settings/avatar-editor.tsx", "AvatarEditorSkeleton", "hint"],
  ["(site)/new/new-workspace-form.tsx", "NewWorkspaceFormSkeleton", "slugHint"],
] as const) {
  test(`${skeleton} draws the words its form does`, () => {
    const source = read(file);
    const uses = source.match(new RegExp(`[{=]\\s*${words}\\b`, "g")) ?? [];
    assert.ok(source.includes(`function ${skeleton}`), `${file} has no ${skeleton}`);
    assert.ok(
      uses.length >= 2,
      `${words} is drawn ${uses.length} time(s) in ${file}: the form and its skeleton should share it`,
    );
  });
}
