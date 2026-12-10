import type { ShikiTransformer, ThemeRegistration } from "shiki/core";

// Code's colors, the brand's own: five roles, each a token the brand sets for light and dark (themes/), so code is
// colored by the stylesheet, never by colors written into the page. Bone (void, in light) for what you send and
// change, the strings; a step down for the rest of the text; the quiet text's grey for keys, flags and attributes; a
// quieter grey for punctuation and comments; and the signal, Acid (its deep shade in light), for one role only: the
// verbs, the keywords and a shell's command. globals.test.ts checks each at 4.5:1 on the block's ground.
//
// Highlighted on the server only, by lib/highlight for the components (components/code.tsx) and by the docs' MDX with
// this theme and transformer, so the browser downloads no highlighter: each token arrives as a span with its role's
// class. This file holds no highlighter itself, so a client component can name the roles without bringing one.

export const syntaxRoles = ["text", "string", "property", "quiet", "signal"] as const;
export type SyntaxRole = (typeof syntaxRoles)[number];

/** Each role's utility (globals.css maps --color-syntax-* to the brand's --syntax-*), written out so Tailwind sees it. */
export const syntaxClass: Record<SyntaxRole, string> = {
  text: "text-syntax-text",
  string: "text-syntax-string",
  property: "text-syntax-property",
  quiet: "text-syntax-quiet",
  signal: "text-syntax-signal",
};

const role = (r: SyntaxRole) => `var(--syntax-${r})`;

/** The theme: TextMate scopes to roles. A deeper scope wins, so `keyword.operator` overrides `keyword`. */
export const syntaxTheme: ThemeRegistration = {
  name: "harbinger",
  type: "dark",
  colors: { "editor.foreground": role("text"), "editor.background": "var(--card)" },
  fg: role("text"),
  bg: "var(--card)",
  tokenColors: [
    {
      scope: ["string", "string.unquoted", "constant.numeric", "constant.character", "markup.inline.raw"],
      settings: { foreground: role("string") },
    },
    {
      // Quotes belong to their string, not to the punctuation.
      scope: ["punctuation.definition.string", "string punctuation.definition.string"],
      settings: { foreground: role("string") },
    },
    {
      scope: [
        "support.type.property-name",
        "meta.object-literal.key",
        "entity.other.attribute-name",
        "constant.other.option",
        "variable.parameter",
        "meta.property-name",
        "support.type.property-name.css",
        "entity.name.tag.yaml",
        // A key's quotes, as the key; a shell's variable, the part of a command you'd fill in.
        "punctuation.support.type.property-name",
        "variable.other.normal.shell",
        "punctuation.definition.variable.shell",
      ],
      settings: { foreground: role("property") },
    },
    {
      scope: [
        "comment",
        "punctuation",
        "meta.brace",
        "keyword.operator",
        "punctuation.definition.comment",
        "constant.character.escape.line-continuation",
      ],
      settings: { foreground: role("quiet") },
    },
    {
      // A template's ${…} is code again, not the string around it.
      scope: ["meta.template.expression", "meta.embedded"],
      settings: { foreground: role("text") },
    },
    {
      scope: [
        "keyword",
        "storage",
        "constant.language",
        "variable.language",
        "keyword.operator.new",
        "keyword.operator.expression",
        "keyword.operator.word",
        "keyword.operator.logical.sql",
        "entity.name.command",
        "support.function.builtin.shell",
        "markup.heading",
      ],
      settings: { foreground: role("signal") },
    },
    {
      // Inside a template's ${…}, the expression is code again, its braces the signal's.
      scope: ["punctuation.definition.template-expression", "punctuation.section.embedded"],
      settings: { foreground: role("signal") },
    },
  ],
};

/** The role a color the theme gave a token stands for. */
export function roleOf(color: string | undefined): SyntaxRole {
  const m = /var\(--syntax-([a-z]+)\)/.exec(color ?? "");
  return m && (syntaxRoles as readonly string[]).includes(m[1]) ? (m[1] as SyntaxRole) : "text";
}

/** For Shiki's HTML (the docs' MDX): each token's inline color becomes its role's class, and the block says its
 * language, so nothing is styled inline and the stylesheet's tokens decide every color. */
export const syntaxTransformer: ShikiTransformer = {
  name: "harbinger:syntax",
  pre(node) {
    node.properties["data-language"] = this.options.lang;
    delete node.properties.style;
  },
  span(node) {
    const style = typeof node.properties.style === "string" ? node.properties.style : "";
    const r = roleOf(style);
    delete node.properties.style;
    this.addClassToHast(node, syntaxClass[r]);
  },
};

/** One line's tokens: its text and role. */
export type SyntaxToken = { content: string; role: SyntaxRole };

const labels: Record<string, string> = {
  bash: "Shell",
  sh: "Shell",
  shell: "Shell",
  shellscript: "Shell",
  zsh: "Shell",
  js: "JavaScript",
  javascript: "JavaScript",
  ts: "TypeScript",
  typescript: "TypeScript",
  md: "Markdown",
  markdown: "Markdown",
  yml: "YAML",
  yaml: "YAML",
  text: "Text",
  txt: "Text",
  plaintext: "Text",
};

/** A language's name as a code block's label shows it: the name people say, or the one it's written with. */
export function languageLabel(language: string): string {
  const n = language.toLowerCase();
  return labels[n] ?? (n ? n.toUpperCase() : "Text");
}
