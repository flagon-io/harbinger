import {
  CodeBlock,
  CodeBlockActions,
  CodeBlockContent,
  CodeBlockCopyButton,
  CodeBlockHeader,
  CodeBlockLine,
  CodeBlockTitle,
} from "@harbinger/ui/components/ui/code-block";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@harbinger/ui/components/ui/tabs";
import { highlightCode } from "@harbinger/ui/lib/highlighter";

// Code, highlighted on the server, with a button to copy it.
export async function CodeSample({ title, language, code }: { title: string; language: string; code: string }) {
  return (
    <CodeBlock>
      <CodeBlockHeader>
        <CodeBlockTitle>{title}</CodeBlockTitle>
        <CodeBlockActions>
          <CodeBlockCopyButton value={code} />
        </CodeBlockActions>
      </CodeBlockHeader>
      <Highlighted language={language} code={code} />
    </CodeBlock>
  );
}

// The same request in each language, one tab each, each with its own copy button.
export async function RequestSamples({ samples }: { samples: { label: string; language: string; code: string }[] }) {
  return (
    <CodeBlock>
      <Tabs defaultValue={samples[0].label}>
        <CodeBlockHeader>
          <CodeBlockTitle>Request</CodeBlockTitle>
          <TabsList variant="line" className="ms-auto">
            {samples.map((s) => (
              <TabsTrigger key={s.label} value={s.label}>
                {s.label}
              </TabsTrigger>
            ))}
          </TabsList>
        </CodeBlockHeader>
        {samples.map((s) => (
          <TabsContent key={s.label} value={s.label} className="relative">
            <CodeBlockActions className="absolute inset-e-3 top-2">
              <CodeBlockCopyButton value={s.code} />
            </CodeBlockActions>
            <Highlighted language={s.language} code={s.code} />
          </TabsContent>
        ))}
      </Tabs>
    </CodeBlock>
  );
}

async function Highlighted({ language, code }: { language: string; code: string }) {
  const lines = await highlightCode(code, language);
  return (
    <CodeBlockContent>
      {lines ? lines.map((line, i) => <CodeBlockLine key={i}>{line}</CodeBlockLine>) : code}
    </CodeBlockContent>
  );
}
