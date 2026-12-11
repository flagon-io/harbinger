import { GlobeIcon } from "lucide-react";
import type { Metadata } from "next";

import { CopyButton } from "@harbinger/ui/components/copy-button";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, type Domain, toSignIn, workspaceBySlug } from "@/lib/api";
import { hostWithinDomain, isVerified, unverifiedFrom } from "@/lib/domains";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";
import { can } from "@/lib/workspaces";

import { MembersOnly } from "../../members-only";
import { AddDomainDialog } from "./add-domain-dialog";
import { CheckNow } from "./check-now";
import { DomainActions } from "./domain-actions";
import { DomainsHeader, domainsSection } from "./domains-header";
import { JoiningSwitch } from "./joining-switch";

export const metadata: Metadata = { title: "Verified domains" };

// The workspace's domains (GET /workspaces/{id}/domains), by name, for its owners and admins: each verified, or the
// TXT record to publish before it can be. Owners add, verify and remove them, and open a verified one to joining
// (anyone with a verified address at it joins without an invitation); admins see them, since they invite people at
// them, and both check a verified one's record now. Anyone else is told who handles them. For its members only
// (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function DomainsPage({ params, searchParams }: PageProps<"/[workspace]/settings/domains">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <Domains slug={slug} cursor={searchParams.then((p) => p.cursor)} />
    </MembersOnly>
  );
}

async function Domains({
  slug: asked,
  cursor: asking,
}: {
  slug: Promise<string>;
  cursor: Promise<string | string[] | undefined>;
}) {
  const [slug, cursor] = await Promise.all([asked, asking]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, name, role } = workspace.data;
  if (!can(role, "seeDomains")) {
    return (
      <>
        <DomainsHeader name={name} />
        <Empty className="flex-none border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <GlobeIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>Only owners verify domains</EmptyTitle>
            <EmptyDescription>To add one, ask an owner: they&apos;re listed under Members.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  const manage = can(role, "manageDomains");
  const res = await api<Domain[]>("GET", listPath(`/workspaces/${id}/domains`, cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  const page = typeof cursor === "string" ? cursor : undefined;
  const next = res.ok ? cursorOf(res.next) : undefined;
  return (
    <>
      <DomainsHeader name={name} />
      {res.ok ? (
        <SettingsSection
          {...domainsSection}
          action={manage && !(res.data.length === 0 && !page && !next) && <AddDomainDialog workspaceId={id} />}
        >
          {res.data.length === 0 && !page && !next ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyMedia variant="icon">
                  <GlobeIcon aria-hidden />
                </EmptyMedia>
                <EmptyTitle>No domains yet</EmptyTitle>
                <EmptyDescription>
                  {manage
                    ? "Add the domain your team's addresses are at, then publish its record to verify it."
                    : "Only owners add domains: ask one of them."}
                </EmptyDescription>
              </EmptyHeader>
              {manage && (
                <EmptyContent>
                  <AddDomainDialog workspaceId={id} />
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <SettingsList label="Domains">
              {res.data.map((d) => (
                <DomainRow key={d.id} workspaceId={id} domain={d} manage={manage} />
              ))}
            </SettingsList>
          )}
          <Pager base={`/${slug}/settings/domains`} cursor={page} next={next} />
        </SettingsSection>
      ) : (
        <LoadError title="The domains can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}

function DomainRow({ workspaceId, domain: d, manage }: { workspaceId: string; domain: Domain; manage: boolean }) {
  const titleId = `domain-${d.id}`;
  const verified = isVerified(d);
  return (
    <ListRow
      icon={<GlobeIcon />}
      title={
        <>
          <span id={titleId} className="min-w-0 break-all">
            {d.unicode}
          </span>
          {d.unicode !== d.domain && (
            <span className="font-mono text-sm break-all text-muted-foreground">{d.domain}</span>
          )}
          {verified && d.failing_since ? (
            <StatusBadge tone="failed">Record missing</StatusBadge>
          ) : verified ? (
            <StatusBadge tone="settled">Verified</StatusBadge>
          ) : (
            <StatusBadge tone="pending">Unverified</StatusBadge>
          )}
        </>
      }
      description={
        verified && d.verified_at ? (
          <>
            Verified <LocalTime value={d.verified_at} />, its subdomains with it · keep its TXT record published
          </>
        ) : (
          <>
            Added <LocalTime value={d.created_at} />. Publish this TXT record at its DNS, then verify it:
          </>
        )
      }
      warning={
        !verified ? (
          <RecordFacts domain={d} />
        ) : (
          <>
            {d.failing_since && (
              <>
                <p className="mt-1 text-sm text-destructive">
                  Its record hasn&apos;t been found since <LocalTime value={d.failing_since} />. Publish it again, or{" "}
                  {d.unicode} stops being verified <LocalTime value={unverifiedFrom(d.failing_since)} />:
                </p>
                <RecordFacts domain={d} />
              </>
            )}
            <CheckNow workspaceId={workspaceId} domain={d} titleId={titleId} />
            <div className="mt-2">
              {manage ? (
                <JoiningSwitch workspaceId={workspaceId} domain={d} />
              ) : (
                <p className="text-sm text-muted-foreground">
                  {d.joining_enabled
                    ? `Anyone with a verified address at ${d.unicode} can join as a member.`
                    : `People at ${d.unicode} join by invitation.`}
                </p>
              )}
            </div>
          </>
        )
      }
      actions={manage && <DomainActions workspaceId={workspaceId} domain={d} titleId={titleId} />}
    />
  );
}

// The record to publish, each part with its copy button: the name as most DNS providers ask for it (within the
// domain's zone), the whole name for those that want it, and the value.
function RecordFacts({ domain: d }: { domain: Domain }) {
  const facts = [
    { term: "Type", value: d.record.type },
    { term: "Name", value: hostWithinDomain(d.record.name, d.domain), copy: `Copy the name of ${d.domain}'s record` },
    { term: "Or in full", value: d.record.name, copy: `Copy the full name of ${d.domain}'s record` },
    { term: "Value", value: d.record.value, copy: `Copy the value of ${d.domain}'s record` },
  ];
  return (
    <dl className="mt-2 grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-1 text-sm">
      {facts.map((f) => (
        <div key={f.term} className="contents">
          <dt className="text-muted-foreground">{f.term}</dt>
          <dd className="flex min-w-0 items-center gap-1">
            <code className="min-w-0 font-mono break-all">{f.value}</code>
            {f.copy && <CopyButton value={f.value} label={f.copy} variant="ghost" size="icon-xs" />}
          </dd>
        </div>
      ))}
    </dl>
  );
}
