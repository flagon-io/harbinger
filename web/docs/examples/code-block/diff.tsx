import { CodeBlock, CodeBlockContent, CodeBlockLine } from "@harbinger/ui/components/ui/code-block";

// A change, line by line: CodeBlockLine marks each as added, removed or highlighted.
export default function CodeBlockDiff() {
  return (
    <CodeBlock className="max-w-xl">
      <CodeBlockContent>
        <CodeBlockLine>{"{"}</CodeBlockLine>
        <CodeBlockLine variant="removed">{'  "name": "Acme",'}</CodeBlockLine>
        <CodeBlockLine variant="added">{'  "name": "Acme Supply",'}</CodeBlockLine>
        <CodeBlockLine variant="highlighted">{'  "slug": "acme-supply"'}</CodeBlockLine>
        <CodeBlockLine>{"}"}</CodeBlockLine>
      </CodeBlockContent>
    </CodeBlock>
  );
}
