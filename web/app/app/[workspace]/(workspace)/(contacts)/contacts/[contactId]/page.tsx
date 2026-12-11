import { Building2Icon, PencilIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";
import { cache } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type Contact, contactLine, formatPhone, kindLabel, siteName } from "@/lib/contacts";
import { type Customer } from "@/lib/customers";
import { RECORD_OBJECTS } from "@/lib/record-life";
import { signedOut } from "@/lib/result";

import { RecordLife, RecordTags } from "@/app/_record-life/record-life";

import { contactsById, memberMap, recordAt, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { ConsentStates } from "@/app/[workspace]/(workspace)/_crm/consent-states";
import { DeleteRecord } from "@/app/[workspace]/(workspace)/_crm/delete-record";
import { MessagesTimeline } from "@/app/[workspace]/(workspace)/_crm/messages-timeline";
import { ownerName } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { deleteContact } from "../actions";
import { customersSection, detailsSection, peopleSection } from "../contacts-sections";
import { MakeCustomer } from "./make-customer";

// The contact at /<slug>/contacts/<id> (GET /workspaces/{id}/contacts/{contactId}): once for the title and once for
// the page, asked once. Another workspace's, or one that's gone, is the workspace's 404.
const contactAt = cache(async (slug: string, contactId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  return { workspace, res: await recordAt<Contact>(workspace.data.id, "contacts", contactId) };
});

export async function generateMetadata({ params }: PageProps<"/[workspace]/contacts/[contactId]">): Promise<Metadata> {
  const { workspace, contactId } = await params;
  const { res } = await contactAt(workspace, contactId);
  // Named with its list too: a customer held by a contact has its name.
  return { title: res?.ok ? `${res.data.name} · Contacts` : "Contact" };
}

const labelled = (value: ReactNode, label: string | null) => (
  <>
    {value}
    {label && <span className="text-muted-foreground"> · {label.charAt(0).toUpperCase() + label.slice(1)}</span>}
  </>
);

// One of the workspace's contacts: who they are and how to reach them, an organization's people, the customers it
// holds or acts for, what they've agreed to receive, and the messages they've been sent. Every member sees it,
// changes it, makes it a customer and deletes it.
export default async function ContactPage({ params }: PageProps<"/[workspace]/contacts/[contactId]">) {
  const { workspace: slug, contactId } = await params;
  const { workspace, res } = await contactAt(slug, contactId);
  if (!workspace.ok || !res) {
    return null;
  }
  if (signedOut(res)) {
    return toSignIn();
  }
  if (res.status === 404 || res.status === 422) {
    notFound();
  }
  if (!res.ok) {
    return (
      <>
        <PageHeader title="Contact" />
        <LoadError title="This contact can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const contact = res.data;
  const workspaceId = workspace.data.id;
  const base = `/${slug}/contacts`;
  const [organizations, owners, people, customers] = await Promise.all([
    contactsById(workspaceId, [contact.organization_id]),
    memberMap(workspaceId),
    contact.kind === "organization"
      ? api<Contact[]>("GET", `${recordPath(workspaceId, "contacts")}?organization_id=${contact.id}&limit=100`)
      : undefined,
    api<Customer[]>("GET", `${recordPath(workspaceId, "customers")}?contact_id=${contact.id}&limit=100`),
  ]);
  const organization = contact.organization_id ? organizations.get(contact.organization_id) : undefined;
  const holds = customers.ok && customers.data.some((c) => c.contact_id === contact.id);

  const facts: [string, ReactNode][] = [["Kind", kindLabel(contact.kind)]];
  if (contact.kind === "person") {
    facts.push(["Job title", contact.title ?? "None given"]);
    facts.push([
      "Organization",
      organization ? (
        <Link href={`${base}/${organization.id}`} className="underline underline-offset-4">
          {organization.name}
        </Link>
      ) : contact.organization_id ? (
        "An organization no longer here"
      ) : (
        "None"
      ),
    ]);
  } else {
    facts.push([
      "Website",
      contact.website ? (
        <NewTabLink href={contact.website} className="underline underline-offset-4">
          {siteName(contact.website)}
        </NewTabLink>
      ) : (
        "None given"
      ),
    ]);
  }
  facts.push([
    contact.emails.length > 1 ? "Emails" : "Email",
    contact.emails.length > 0 ? (
      <ul className="flex flex-col gap-1">
        {contact.emails.map((e) => (
          <li key={e.address} className="break-all">
            {labelled(
              <a href={`mailto:${e.address}`} className="underline underline-offset-4">
                {e.address}
              </a>,
              e.label,
            )}
          </li>
        ))}
      </ul>
    ) : (
      "None given"
    ),
  ]);
  facts.push([
    contact.phones.length > 1 ? "Phone numbers" : "Phone number",
    contact.phones.length > 0 ? (
      <ul className="flex flex-col gap-1">
        {contact.phones.map((p) => (
          <li key={p.number}>
            {labelled(
              <a href={`tel:${p.number}`} className="underline underline-offset-4">
                {formatPhone(p.number)}
              </a>,
              p.label,
            )}
          </li>
        ))}
      </ul>
    ) : (
      "None given"
    ),
  ]);
  facts.push(["Owner", ownerName(owners, contact.owner_id)]);
  facts.push(["Added", <LocalTime key="added" value={contact.created_at} />]);
  facts.push(["Last changed", <LocalTime key="changed" value={contact.updated_at} />]);
  const record = { object: RECORD_OBJECTS.contact, id: contact.id, name: contact.name };

  return (
    <>
      <PageHeader
        title={contact.name}
        actions={
          <>
            <Link href={`${base}/${contact.id}/edit`} className={buttonVariants({ variant: "outline", size: "sm" })}>
              <PencilIcon aria-hidden data-icon="inline-start" />
              Edit
            </Link>
            {customers.ok && !holds && <MakeCustomer slug={slug} workspaceId={workspaceId} contactId={contact.id} />}
          </>
        }
      >
        <p className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">{kindLabel(contact.kind)}</Badge>
          {contact.kind === "person" && (contact.title || organization) && (
            <span>{[contact.title, organization?.name].filter(Boolean).join(" at ")}</span>
          )}
        </p>
        <div className="pt-1">
          <RecordTags workspaceId={workspaceId} record={record} />
        </div>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...detailsSection}>
          <FactList facts={facts} />
        </SettingsSection>
        {people &&
          (people.ok ? (
            <SettingsSection {...peopleSection}>
              {people.data.length === 0 ? (
                <Empty className="border">
                  <EmptyHeader>
                    <EmptyTitle>Nobody here yet</EmptyTitle>
                    <EmptyDescription>
                      When a person&apos;s organization is {contact.name}, they&apos;re listed here.
                    </EmptyDescription>
                  </EmptyHeader>
                </Empty>
              ) : (
                <SettingsList label="People">
                  {people.data.map((p) => (
                    <ListRow
                      key={p.id}
                      icon={<UserRoundIcon />}
                      title={
                        <Link
                          href={`${base}/${p.id}`}
                          className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                        >
                          {p.name}
                        </Link>
                      }
                      description={<span className="wrap-break-word">{contactLine(p)}</span>}
                    />
                  ))}
                </SettingsList>
              )}
            </SettingsSection>
          ) : (
            <LoadError title="Its people can't be loaded just now" requestId={people.requestId} />
          ))}
        {customers.ok ? (
          <SettingsSection {...customersSection}>
            {customers.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Not a customer yet</EmptyTitle>
                  <EmptyDescription>
                    Make {contact.name} a customer to bill them, keep their places, and say who acts for them.
                  </EmptyDescription>
                </EmptyHeader>
                <EmptyContent>
                  <MakeCustomer slug={slug} workspaceId={workspaceId} contactId={contact.id} />
                </EmptyContent>
              </Empty>
            ) : (
              <SettingsList label="Customers">
                {customers.data.map((c) => (
                  <ListRow
                    key={c.id}
                    icon={<Building2Icon />}
                    title={
                      <>
                        <Link
                          href={`/${slug}/customers/${c.id}`}
                          className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                        >
                          {c.name}
                        </Link>
                        {c.contact_id === contact.id && <Badge variant="secondary">Holder</Badge>}
                      </>
                    }
                    description={c.contact_id === contact.id ? `Held by ${contact.name}` : `Acts for it in a role`}
                  />
                ))}
              </SettingsList>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Its customers can't be loaded just now" requestId={customers.requestId} />
        )}
        <ConsentStates workspaceId={workspaceId} contactId={contact.id} sectionId="contact-consent" />
        <MessagesTimeline
          workspaceId={workspaceId}
          contactIds={[contact.id]}
          sectionId="contact-messages"
          empty={`Email and texts sent to ${contact.name}, by a workflow or a member, are listed here.`}
        />
        <RecordLife workspaceId={workspaceId} record={record} />
        <DeleteRecord
          noun="contact"
          name={contact.name}
          consequence="It's gone from the workspace's lists and searches. Customers and deals that name it stay as they are."
          remove={deleteContact.bind(null, slug, workspaceId, contact.id)}
        />
      </div>
    </>
  );
}
