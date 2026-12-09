import { CodeBlock, CodeBlockContent } from "@harbinger/ui/components/ui/code-block";

export default function CodeBlockDestructive() {
  return (
    <CodeBlock variant="destructive">
      <CodeBlockContent>{`{ "message": "name is required" }`}</CodeBlockContent>
    </CodeBlock>
  );
}
