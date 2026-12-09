import { CodeBlock, CodeBlockContent } from "@harbinger/ui/components/ui/code-block";

export default function CodeBlockDefault() {
  return (
    <CodeBlock>
      <CodeBlockContent>{`{ "name": "Acme Supply" }`}</CodeBlockContent>
    </CodeBlock>
  );
}
