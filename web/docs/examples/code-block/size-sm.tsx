import { CodeBlock, CodeBlockContent } from "@harbinger/ui/components/ui/code-block";

export default function CodeBlockSizeSm() {
  return (
    <CodeBlock size="sm">
      <CodeBlockContent>{`{ "name": "Acme Supply" }`}</CodeBlockContent>
    </CodeBlock>
  );
}
