import { CodeLines, CodeView } from "@harbinger/ui/components/code-view";
import { highlight } from "@harbinger/ui/lib/highlight";
import { languageLabel } from "@harbinger/ui/lib/syntax";

/**
 * Code to read and copy, highlighted in the brand's theme on the server: no highlighter reaches the browser. A server
 * component; a client component shows code through CodeView with lines it has already.
 *
 * shadcn override: brand-syntax. shadcn's highlighter (lib/highlighter) colors code with a generic editor theme, its
 * colors written inline on every token, two of them under AA on our grounds. Ours (lib/highlight) colors it with the
 * brand's five roles (lib/syntax), as classes the brand's tokens set, and the apps' lint keeps shadcn's out.
 */
export async function Code({
  code,
  language,
  title,
  copy,
  className,
}: {
  code: string;
  /** its language, as a fenced block names it: sh, js, json, tsx… */
  language: string;
  /** the header's label; the language's name without one */
  title?: string;
  copy?: boolean;
  className?: string;
}) {
  const lines = await highlight(code, language);
  return (
    <CodeView
      title={title ?? languageLabel(language)}
      panes={[{ label: languageLabel(language), code, lines: <CodeLines lines={lines} /> }]}
      copy={copy}
      className={className}
    />
  );
}

/** The same thing in several languages, a tab each, under one title: the copy button copies the one showing. */
export async function CodeTabs({
  title,
  samples,
  className,
}: {
  title: string;
  samples: { label: string; language: string; code: string }[];
  className?: string;
}) {
  const panes = await Promise.all(
    samples.map(async (s) => ({
      label: s.label,
      code: s.code,
      lines: <CodeLines lines={await highlight(s.code, s.language)} />,
    })),
  );
  return <CodeView title={title} panes={panes} className={className} />;
}
