import { createShikiHighlighter } from "fumadocs-core/highlight/shiki";
import {
  rehypeCodeDefaultOptions,
  rehypeCodeFromHighlighter,
  transformerTab,
} from "fumadocs-core/mdx-plugins/rehype-code.core";
import { createHighlighter } from "shiki";

import { syntaxTheme, syntaxTransformer } from "@harbinger/ui/lib/syntax";

// Code, highlighted as a page compiles, in the brand's theme, as the design system's components highlight it: by
// Shiki, from the same theme (lib/syntax in web/ui), each token a span with its role's class, and the block saying its
// language, which the page's code block (components/code-pre.tsx) shows in its header. Fumadocs' own highlighter takes
// another theme format, so the preset's is replaced by Fumadocs' plugin over Shiki. Its tokens stay elements (the
// plugin's default), as the page's code block reads each line from them. Both of lib/source.ts's collections use it.
export const rehypeCode = () =>
  rehypeCodeFromHighlighter(
    ({ transformers }) =>
      createShikiHighlighter(() => createHighlighter({ themes: [syntaxTheme], langs: [] }), {
        themes: { light: syntaxTheme },
        defaultColor: "light",
        transformers,
      }),
    {
      ...rehypeCodeDefaultOptions(),
      transformers: [...(rehypeCodeDefaultOptions().transformers ?? []), transformerTab(), syntaxTransformer],
      icon: false,
    },
  );
