import { Building2Icon, PlusIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type Contact, contactFilter, contactLine, kindLabel, listQuery } from "@/lib/contacts";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { contactsById, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { RecordFilter, ViewLinks } from "@/app/[workspace]/(workspace)/_crm/record-filter";
import { allContactsSection, contactsIntro } from "./contacts-sections";

export const metadata: Metadata = { title: "Contacts" };

const EMPTY_TITLE = { all: "No contacts yet", person: "No people yet", organization: "No organizations yet" };

// The workspace's contacts (GET /workspaces/{id}/contacts), by name, a page at a time: people and organizations, each
// with who they are and how to reach them, linking to their page. A search narrows them by name or email, and the
// views to people or organizations alone. Every member sees and adds them. The layout has already turned away anyone
// who isn't in the workspace.
export default async function ContactsPage({ params, searchParams }: PageProps<"/[workspace]/contacts">) {
  const [{ workspace: slug }, { cursor, q, kind }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const filter = contactFilter(q, kind);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const res = await api<Contact[]>("GET", `${recordPath(id, "contacts")}${listQuery(filter, page)}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  // Each person's organization, named on their row.
  const organizations = res.ok
    ? await contactsById(
        id,
        res.data.map((c) => c.organization_id),
      )
    : new Map();
  const base = `/${slug}/contacts`;
  const searched = Boolean(filter.q);
  return (
    <>
      <SettingsHeader title="Contacts">
        <p>{contactsIntro}</p>
      </SettingsHeader>
      {res.ok ? (
        <SettingsSection
          {...allContactsSection}
          action={
            <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New contact
            </Link>
          }
        >
          <div className="flex flex-col gap-3">
            <RecordFilter
              action={base}
              label="Contacts"
              name="Search contacts by name or email"
              placeholder="Name or email"
              value={filter.q}
              keep={{ kind: filter.kind }}
            />
            <ViewLinks
              label="Show"
              views={[
                { href: `${base}${listQuery({ q: filter.q })}`, label: "Everyone", current: !filter.kind },
                {
                  href: `${base}${listQuery({ q: filter.q, kind: "person" })}`,
                  label: "People",
                  current: filter.kind === "person",
                },
                {
                  href: `${base}${listQuery({ q: filter.q, kind: "organization" })}`,
                  label: "Organizations",
                  current: filter.kind === "organization",
                },
              ]}
            />
          </div>
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{searched ? "No contact matches" : EMPTY_TITLE[filter.kind ?? "all"]}</EmptyTitle>
                <EmptyDescription>
                  {searched
                    ? "No name or email has what you typed. Try fewer letters, or clear the search."
                    : "Add the people and organizations the business talks to: customers, suppliers, anyone."}
                </EmptyDescription>
              </EmptyHeader>
              {!searched && (
                <EmptyContent>
                  <Link href={`${base}/new`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                    <PlusIcon aria-hidden data-icon="inline-start" />
                    New contact
                  </Link>
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <SettingsList label="Contacts">
              {res.data.map((c) => (
                <ListRow
                  key={c.id}
                  icon={c.kind === "organization" ? <Building2Icon /> : <UserRoundIcon />}
                  title={
                    <>
                      <Link
                        href={`${base}/${c.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {c.name}
                      </Link>
                      {!filter.kind && <Badge variant="outline">{kindLabel(c.kind)}</Badge>}
                    </>
                  }
                  description={
                    <span className="wrap-break-word">
                      {contactLine(c, c.organization_id ? organizations.get(c.organization_id) : undefined)}
                    </span>
                  }
                />
              ))}
            </SettingsList>
          )}
          <Pager
            base={`${base}${listQuery(filter)}`}
            cursor={page}
            next={cursorOf(res.next)}
            first="First"
            more="More"
          />
        </SettingsSection>
      ) : (
        <LoadError title="The contacts can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
