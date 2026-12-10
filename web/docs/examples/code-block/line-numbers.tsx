import { CodeBlock, CodeBlockContent } from "@harbinger/ui/components/ui/code-block";

const response = `{
  "id": "workspace_01jejw4zryfh5stagv7h6nwvvg",
  "name": "Acme Supply",
  "slug": "acme-supply",
  "created_at": "2026-12-01T09:00:00Z"
}`;

// lineNumbers splits a string into numbered lines; wrap wraps long ones instead of scrolling.
export default function CodeBlockLineNumbers() {
  return (
    <CodeBlock className="max-w-xl">
      <CodeBlockContent lineNumbers>{response}</CodeBlockContent>
    </CodeBlock>
  );
}
