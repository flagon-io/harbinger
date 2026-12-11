import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { Inline } from "@/components/reference/inline";
import { MethodBadge } from "@/components/reference/method-badge";
import { OperationSection } from "@/components/reference/operation";
import { ReferenceShell } from "@/components/reference/shell";
import { ReferenceUnavailable } from "@/components/reference/unavailable";
import { docsPage } from "@/lib/metadata";
import { loadReference } from "@/lib/reference/load";
import { urls } from "@/lib/site";

// A group of operations (a tag in the API's document): what it's for, an index of its operations, then each in full.
export default async function ReferenceGroup(props: PageProps<"/api/reference/[group]">) {
  const { group: slug } = await props.params;
  const reference = await loadReference();
  const group = reference?.groups.find((g) => g.slug === slug);
  if (reference && !group) notFound();
  const { api } = urls();
  return (
    <ReferenceShell>
      <p className="text-sm font-semibold tracking-wide text-brand uppercase">
        <Link href="/api/reference" className="hover:underline hover:underline-offset-4">
          API reference
        </Link>
      </p>
      {!group ? (
        <div className="mt-6">
          <ReferenceUnavailable />
        </div>
      ) : (
        <>
          <h1 className="mt-2 font-semibold tracking-tight text-4xl">{group.name}</h1>
          {group.description && (
            <p className="mt-3 max-w-measure text-lg text-muted-foreground">
              <Inline text={group.description} />
            </p>
          )}
          <nav aria-label={`${group.name} operations`} className="mt-8 mb-4 max-w-measure rounded-xl border p-2">
            <ul className="flex flex-col">
              {group.operations.map((op) => (
                <li key={op.id}>
                  <a
                    href={`#${op.id}`}
                    className="grid grid-cols-[4.5rem_minmax(0,1fr)_auto] items-center gap-3 rounded-lg px-3 py-2 text-sm hover:bg-muted"
                  >
                    <MethodBadge method={op.method} className="justify-self-start" />
                    <span className="font-medium text-foreground">{op.summary}</span>
                    <code className="hidden font-mono text-xs text-muted-foreground sm:block">{op.path}</code>
                  </a>
                </li>
              ))}
            </ul>
          </nav>
          {group.operations.map((op) => (
            <OperationSection key={op.id} op={op} api={api} />
          ))}
        </>
      )}
    </ReferenceShell>
  );
}

export async function generateMetadata(props: PageProps<"/api/reference/[group]">): Promise<Metadata> {
  const { group: slug } = await props.params;
  const reference = await loadReference();
  const group = reference?.groups.find((g) => g.slug === slug);
  return docsPage({
    title: group ? `${group.name} · API reference` : "API reference",
    description: group?.description,
    path: `/api/reference/${encodeURIComponent(slug)}`,
    ownImage: true,
  });
}
