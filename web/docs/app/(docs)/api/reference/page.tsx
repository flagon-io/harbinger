import type { Metadata } from "next";
import Link from "next/link";

import { CodeSample } from "@/components/reference/code-sample";
import { Inline } from "@/components/reference/inline";
import { MethodBadge } from "@/components/reference/method-badge";
import { ReferenceShell } from "@/components/reference/shell";
import { ReferenceUnavailable } from "@/components/reference/unavailable";
import { docsPage } from "@/lib/metadata";
import { loadReference } from "@/lib/reference/load";
import { urls } from "@/lib/site";

export const metadata: Metadata = docsPage({
  title: "API reference",
  description: "Every operation the API has: what it takes, what it returns, and an example of each.",
  path: "/api/reference",
});

// The reference's front page: where the API is, how to call it, and every operation it has, by group. Rendered from
// the running API's OpenAPI document as each request comes in, so it's always what the API does.
export default async function ReferenceOverview() {
  const reference = await loadReference();
  const { api } = urls();
  return (
    <ReferenceShell reference={reference}>
      <div className="mx-auto max-w-measure">
        <p className="text-sm font-semibold tracking-wide text-brand uppercase">API</p>
        <h1 className="mt-2 font-display text-4xl">API reference</h1>
        <p className="mt-3 max-w-measure text-lg text-muted-foreground">
          {reference?.doc.info.description ? (
            <Inline text={reference.doc.info.description} />
          ) : (
            "Everything Harbinger does, over HTTPS, in JSON."
          )}
        </p>
        {!reference ? (
          <div className="mt-10">
            <ReferenceUnavailable />
          </div>
        ) : (
          <>
            <div className="mt-10 grid items-start gap-8">
              <dl className="flex flex-col gap-6 text-sm">
                <div>
                  <dt className="font-semibold text-foreground">Base URL</dt>
                  <dd className="mt-1 text-muted-foreground">
                    <code className="font-mono text-foreground">{api}</code>, version {reference.doc.info.version}.
                  </dd>
                </div>
                <div>
                  <dt className="font-semibold text-foreground">Authentication</dt>
                  <dd className="mt-1 text-muted-foreground">
                    Sign in for a session&apos;s token, then send it as a bearer token on every request made for
                    someone.{" "}
                    <Link href="/api#authentication" className="text-foreground underline underline-offset-4">
                      How
                    </Link>
                  </dd>
                </div>
                <div>
                  <dt className="font-semibold text-foreground">Errors</dt>
                  <dd className="mt-1 text-muted-foreground">
                    One shape for every error, with what&apos;s wrong at each field.{" "}
                    <Link href="/api#errors" className="text-foreground underline underline-offset-4">
                      The shape
                    </Link>
                  </dd>
                </div>
                <div>
                  <dt className="font-semibold text-foreground">OpenAPI</dt>
                  <dd className="mt-1 text-muted-foreground">
                    The document this reference is rendered from, for your own tools:{" "}
                    <a href={`${api}/openapi.json`} className="text-foreground underline underline-offset-4">
                      openapi.json
                    </a>{" "}
                    or{" "}
                    <a href={`${api}/openapi.yaml`} className="text-foreground underline underline-offset-4">
                      openapi.yaml
                    </a>
                    .
                  </dd>
                </div>
              </dl>
              <CodeSample title="Start here" language="sh" code={`curl ${api}/`} />
            </div>

            <div className="mt-14 grid items-start gap-6 md:grid-cols-2">
              {reference.groups.map((group) => (
                <section key={group.slug} className="flex flex-col rounded-xl border">
                  <div className="border-b p-5">
                    <h2 className="font-display text-xl">
                      <Link href={`/api/reference/${group.slug}`} className="hover:underline hover:underline-offset-4">
                        {group.name}
                      </Link>
                    </h2>
                    {group.description && (
                      <p className="mt-1 text-sm text-muted-foreground">
                        <Inline text={group.description} />
                      </p>
                    )}
                  </div>
                  <ul className="flex flex-col p-2">
                    {group.operations.map((op) => (
                      <li key={op.id}>
                        <Link
                          href={`/api/reference/${group.slug}#${op.id}`}
                          className="grid grid-cols-[4.5rem_minmax(0,1fr)] items-center gap-3 rounded-lg px-3 py-2 text-sm hover:bg-muted"
                        >
                          <MethodBadge method={op.method} className="justify-self-start" />
                          <span className="flex min-w-0 flex-col">
                            <span className="font-medium text-foreground">{op.summary}</span>
                            <code className="truncate font-mono text-xs text-muted-foreground">{op.path}</code>
                          </span>
                        </Link>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>
          </>
        )}
      </div>
    </ReferenceShell>
  );
}
