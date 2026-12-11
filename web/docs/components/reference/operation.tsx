import { LockIcon, LockOpenIcon } from "lucide-react";
import Link from "next/link";
import type { ReactNode } from "react";

import { Code, CodeTabs } from "@harbinger/ui/components/code";

import { curl, javascript, type Operation } from "@/lib/reference/operations";

import { Fields } from "./fields";
import { Inline } from "./inline";
import { MethodBadge } from "./method-badge";

// One operation: what it does, who may call it, what it takes, what it returns and the errors it names, at the left;
// then the request and an example response under it.
export async function OperationSection({ op, api }: { op: Operation; api: string }) {
  const success = op.success;
  return (
    <section aria-labelledby={op.id} className="flex flex-col gap-8 border-t py-12">
      <div className="flex min-w-0 flex-col gap-8">
        <header className="flex flex-col gap-3">
          <h2 id={op.id} className="font-semibold tracking-tight text-2xl">
            <a href={`#${op.id}`} className="hover:underline hover:decoration-brand hover:underline-offset-4">
              {op.summary}
            </a>
          </h2>
          <p className="flex flex-wrap items-center gap-2">
            <MethodBadge method={op.method} />
            <code className="font-mono text-sm break-all text-foreground">{op.path}</code>
          </p>
          {op.description && (
            <p className="text-muted-foreground">
              <Inline text={op.description} />
            </p>
          )}
        </header>

        <Block title="Authorization">
          {op.signedIn ? (
            <p className="flex items-start gap-2 text-sm text-muted-foreground">
              <LockIcon className="mt-0.5 size-4 shrink-0 text-foreground" />
              <span>
                Someone signed in: their session&apos;s token, as{" "}
                <code className="font-mono text-foreground">Authorization: Bearer …</code> (
                <Link href="/api#authentication" className="text-foreground underline underline-offset-4">
                  Authentication
                </Link>
                ).
              </span>
            </p>
          ) : (
            <p className="flex items-start gap-2 text-sm text-muted-foreground">
              <LockOpenIcon className="mt-0.5 size-4 shrink-0" />
              None: anyone can call it.
            </p>
          )}
        </Block>

        {op.parameters.length > 0 && (
          <Block title="Parameters">
            <Fields fields={op.parameters} />
          </Block>
        )}
        {op.body.length > 0 && (
          <Block title="Body">
            <Fields fields={op.body} />
          </Block>
        )}
        {success && (
          <Block title="Returns">
            <p className="mb-4 text-sm text-muted-foreground">
              <span className="font-mono font-medium text-foreground">{success.status}</span>
              {success.description && <> {success.description}</>}
              {success.fields.length > 0 && (success.list ? ": a list, each item with these fields." : ".")}
            </p>
            {success.fields.length > 0 && <Fields fields={success.fields} />}
          </Block>
        )}
        <Block title="Errors">
          {op.errors.length > 0 && (
            <ul className="mb-3 flex flex-col gap-1.5 text-sm text-muted-foreground">
              {op.errors.map((e) => (
                <li key={e.status}>
                  <span className="font-mono font-medium text-foreground">{e.status}</span> {e.description}
                </li>
              ))}
            </ul>
          )}
          <p className="text-sm text-muted-foreground">
            {op.errors.length > 0 ? "Any other error" : "Any error"} comes in the{" "}
            <Link href="/api#errors" className="text-foreground underline underline-offset-4">
              shape every error has
            </Link>
            {op.body.length > 0 && ", with a 422 naming each field that's wrong"}.
          </p>
        </Block>
      </div>

      <div className="flex min-w-0 flex-col gap-4">
        <CodeTabs
          title="Request"
          samples={[
            { label: "curl", language: "sh", code: curl(op, api) },
            { label: "JavaScript", language: "js", code: javascript(op, api) },
          ]}
        />
        {success?.example !== undefined && (
          <Code
            title={`Response · ${success.status}`}
            language="json"
            code={JSON.stringify(success.example, null, 2)}
          />
        )}
      </div>
    </section>
  );
}

function Block({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div>
      <h3 className="mb-3 text-sm font-semibold text-foreground">{title}</h3>
      {children}
    </div>
  );
}
