import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockTitle,
} from "@harbinger/ui/components/ui/code-block";

const request = `curl https://api.useharbinger.com/workspaces \\
  -H "Authorization: Bearer $HARBINGER_TOKEN"`;

// Code someone will copy into their own terminal: a request, with its title and a copy button.
export default function CodeBlockDemo() {
  return (
    <CodeBlock className="max-w-xl">
      <CodeBlockHeader>
        <CodeBlockTitle>List your workspaces</CodeBlockTitle>
        <CodeBlockActions>
          <CodeBlockCopyButton value={request} />
        </CodeBlockActions>
      </CodeBlockHeader>
      <CodeBlockContent>{request}</CodeBlockContent>
    </CodeBlock>
  );
}
