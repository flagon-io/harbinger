import { Children, isValidElement, type ComponentProps, type ReactElement, type ReactNode } from "react";

import { CodeView } from "@harbinger/ui/components/code-view";
import { CodeBlockLine } from "@harbinger/ui/components/ui/code-block";
import { languageLabel } from "@harbinger/ui/lib/syntax";

type Line = ReactElement<{ className?: string; children?: ReactNode }>;

// A page's fenced code block, as the design system draws every code block (CodeView): highlighted as the page compiled
// (lib/source.ts), labeled with its title or its language, and copied whole by its button. A block written with
// `noCopy` has no button, as the gallery's source does, beside its own.
export function CodePre({
  children,
  title,
  allowCopy,
  "data-language": language = "text",
}: ComponentProps<"pre"> & { "data-language"?: string; title?: string; allowCopy?: string }) {
  const code = Children.toArray(children).find(isValidElement) as Line | undefined;
  const lines = Children.toArray(code?.props.children).filter(isValidElement) as Line[];
  return (
    <CodeView
      title={title ?? languageLabel(language)}
      copy={allowCopy !== "false"}
      className="not-prose"
      panes={[
        {
          label: languageLabel(language),
          code: lines.map((l) => text(l.props.children)).join("\n"),
          lines: lines.map((l, i) => (
            <CodeBlockLine key={i} variant={variant(l.props.className)}>
              {l.props.children}
            </CodeBlockLine>
          )),
        },
      ]}
    />
  );
}

// Shiki's notations ([!code highlight], [!code ++], [!code --]) as the design system marks a line.
function variant(className = ""): "default" | "added" | "removed" | "highlighted" {
  const c = className.split(" ");
  if (c.includes("add")) return "added";
  if (c.includes("remove")) return "removed";
  return c.includes("highlighted") ? "highlighted" : "default";
}

function text(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(text).join("");
  if (isValidElement<{ children?: ReactNode }>(node)) return text(node.props.children);
  return "";
}
