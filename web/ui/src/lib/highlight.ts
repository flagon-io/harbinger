import { createHighlighterCore, type HighlighterCore } from "shiki/core";
import { createJavaScriptRegexEngine } from "shiki/engine/javascript";

import { roleOf, type SyntaxToken, syntaxTheme } from "./syntax.ts";

// Code highlighted in the brand's theme (lib/syntax), on the server: components/code.tsx calls it as it renders, so the
// page arrives colored and the browser loads none of this. In place of shadcn's lib/highlighter, which colors code
// with a generic editor theme (components/code.tsx says why).

// The languages, each loaded the first time it's used.
const languages = {
  bash: () => import("shiki/langs/shellscript.mjs"),
  css: () => import("shiki/langs/css.mjs"),
  diff: () => import("shiki/langs/diff.mjs"),
  html: () => import("shiki/langs/html.mjs"),
  http: () => import("shiki/langs/http.mjs"),
  javascript: () => import("shiki/langs/javascript.mjs"),
  json: () => import("shiki/langs/json.mjs"),
  jsx: () => import("shiki/langs/jsx.mjs"),
  markdown: () => import("shiki/langs/markdown.mjs"),
  sql: () => import("shiki/langs/sql.mjs"),
  tsx: () => import("shiki/langs/tsx.mjs"),
  typescript: () => import("shiki/langs/typescript.mjs"),
  yaml: () => import("shiki/langs/yaml.mjs"),
};
type Language = keyof typeof languages;

const aliases: Record<string, Language> = {
  js: "javascript",
  md: "markdown",
  sh: "bash",
  shell: "bash",
  shellscript: "bash",
  ts: "typescript",
  yml: "yaml",
  zsh: "bash",
};

function languageOf(name: string): Language | null {
  const n = name.toLowerCase();
  return n in languages ? (n as Language) : (aliases[n] ?? null);
}

let highlighter: Promise<HighlighterCore> | undefined;

/** Code as lines of tokens, each with its role; a language that isn't listed comes back as plain text. */
export async function highlight(code: string, language: string): Promise<SyntaxToken[][]> {
  const lang = languageOf(language);
  if (!lang) return code.split("\n").map((line) => (line ? [{ content: line, role: "text" as const }] : []));
  highlighter ??= createHighlighterCore({
    themes: [syntaxTheme],
    langs: [],
    engine: createJavaScriptRegexEngine({ forgiving: true }),
  });
  const shiki = await highlighter;
  if (!shiki.getLoadedLanguages().includes(lang)) await shiki.loadLanguage(languages[lang]);
  return shiki
    .codeToTokens(code, { lang, theme: syntaxTheme.name! })
    .tokens.map((line) => line.map((t) => ({ content: t.content, role: roleOf(t.color) })));
}
