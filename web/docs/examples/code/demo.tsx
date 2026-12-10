import { CodeLines, CodeView } from "@harbinger/ui/components/code-view";
import type { SyntaxToken } from "@harbinger/ui/lib/syntax";

const curl = `curl https://api.useharbinger.com/workspaces \\
  -H "Authorization: Bearer $HARBINGER_TOKEN"`;

const fetchCode = `const res = await fetch("https://api.useharbinger.com/workspaces", {
  headers: { Authorization: \`Bearer \${token}\` },
});`;

// What <CodeTabs> hands CodeView once it's highlighted the samples on the server. A live example runs in the
// browser, where there's no highlighter, so these are the tokens it would have made.
const t = (role: SyntaxToken["role"], content: string): SyntaxToken => ({ role, content });
const curlLines: SyntaxToken[][] = [
  [t("signal", "curl"), t("text", " "), t("string", "https://api.useharbinger.com/workspaces"), t("quiet", " \\")],
  [
    t("text", "  "),
    t("property", "-H"),
    t("text", " "),
    t("string", '"Authorization: Bearer '),
    t("property", "$HARBINGER_TOKEN"),
    t("string", '"'),
  ],
];
const fetchLines: SyntaxToken[][] = [
  [
    t("signal", "const"),
    t("text", " res "),
    t("quiet", "="),
    t("text", " "),
    t("signal", "await"),
    t("text", " fetch"),
    t("quiet", "("),
    t("string", '"https://api.useharbinger.com/workspaces"'),
    t("quiet", ", {"),
  ],
  [
    t("text", "  "),
    t("property", "headers"),
    t("quiet", ": { "),
    t("property", "Authorization"),
    t("quiet", ": "),
    t("string", "`Bearer "),
    t("signal", "${"),
    t("text", "token"),
    t("signal", "}"),
    t("string", "`"),
    t("quiet", " },"),
  ],
  [t("quiet", "});")],
];

// The same request two ways, a tab each, under one title: the copy button copies the one that's showing.
export default function CodeDemo() {
  return (
    <CodeView
      title="Request"
      className="max-w-xl"
      panes={[
        { label: "curl", code: curl, lines: <CodeLines lines={curlLines} /> },
        { label: "JavaScript", code: fetchCode, lines: <CodeLines lines={fetchLines} /> },
      ]}
    />
  );
}
