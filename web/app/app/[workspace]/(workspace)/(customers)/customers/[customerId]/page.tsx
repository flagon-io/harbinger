import { HandshakeIcon, MapPinIcon, PencilIcon, PlusIcon, ReceiptTextIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";

import { LocalTime } from "@harbinger/ui/components/local-time";
import { FactList, SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { kindLabel } from "@/lib/contacts";
import { type Customer, type CustomerRole, type Place, addressLine, currencyLabel, roleLabel } from "@/lib/customers";
import { signedOut } from "@/lib/result";
import { RECORD_OBJECTS } from "@/lib/record-life";
import { type Deal, formatDay, formatMoney } from "@/lib/sales";

import { RecordLife, RecordTags } from "@/app/_record-life/record-life";

import { contactsById, memberMap, recordAt, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { DeleteRecord } from "@/app/[workspace]/(workspace)/_crm/delete-record";
import { ownerName } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { MessagesTimeline } from "@/app/[workspace]/(workspace)/_crm/messages-timeline";
import { RecordFiles } from "@/app/[workspace]/(workspace)/_files/record-files";
import { CustomerAgreements } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/customer-agreements";
import { CustomerJobs } from "@/app/[workspace]/(workspace)/(field-service)/_jobs/customer-jobs";
import { CustomerInvoices } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/customer-invoices";
import { deleteCustomer, removePlace, removeRole } from "../actions";
import { dealsSection, detailsSection, placesSection, rolesSection } from "../customers-sections";
import { PlaceDialog } from "./place-dialog";
import { RemoveButton } from "./remove-button";
import { RoleDialog } from "./role-dialog";

// The customer at /<slug>/customers/<id> (GET /workspaces/{id}/customers/{customerId}): once for the title and once
// for the page, asked once. Another workspace's, or one that's gone, is the workspace's 404.
const customerAt = cache(async (slug: string, customerId: string) => {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return { workspace, res: undefined };
  }
  return { workspace, res: await recordAt<Customer>(workspace.data.id, "customers", customerId) };
});

export async function generateMetadata({
  params,
}: PageProps<"/[workspace]/customers/[customerId]">): Promise<Metadata> {
  const { workspace, customerId } = await params;
  const { res } = await customerAt(workspace, customerId);
  // Named with its list too: it has the name of the contact who holds it.
  return { title: res?.ok ? `${res.data.name} · Customers` : "Customer" };
}

// One of the workspace's customers: who holds it and how it's billed, the places work happens for it, the contacts
// who act for it in roles, what's being sold to it, and the messages sent to them; and, from each app the workspace
// installed, its agreements, jobs and latest invoices, each its own app's section. Every member sees and changes all
// of it.
export default async function CustomerPage({ params }: PageProps<"/[workspace]/customers/[customerId]">) {
  const { workspace: slug, customerId } = await params;
  const { workspace, res } = await customerAt(slug, customerId);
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
        <PageHeader title="Customer" />
        <LoadError title="This customer can't be loaded just now" requestId={res.requestId} />
      </>
    );
  }
  const customer = res.data;
  const workspaceId = workspace.data.id;
  const [places, roles, deals, owners] = await Promise.all([
    api<Place[]>("GET", `${recordPath(workspaceId, "customers", customer.id, "places")}?limit=100`),
    api<CustomerRole[]>("GET", `${recordPath(workspaceId, "customers", customer.id, "roles")}?limit=100`),
    api<Deal[]>("GET", `${recordPath(workspaceId, "deals")}?customer_id=${customer.id}&limit=25`),
    memberMap(workspaceId),
  ]);
  const contacts = await contactsById(workspaceId, [
    customer.contact_id,
    ...(roles.ok ? roles.data.map((r) => r.contact_id) : []),
  ]);
  const holder = contacts.get(customer.contact_id);
  const contactLink = (id: string, fallback: string) => {
    const c = contacts.get(id);
    return c ? (
      <Link href={`/${slug}/contacts/${c.id}`} className="underline underline-offset-4">
        {c.name}
      </Link>
    ) : (
      fallback
    );
  };
  const lastCountry = places.ok ? places.data.at(-1)?.address.country : undefined;
  const record = { object: RECORD_OBJECTS.customer, id: customer.id, name: customer.name };

  return (
    <>
      <PageHeader
        title={customer.name}
        actions={
          <>
            <Link
              href={`/${slug}/customers/${customer.id}/edit`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <PencilIcon aria-hidden data-icon="inline-start" />
              Edit
            </Link>
            <Link
              href={`/${slug}/customers/${customer.id}/billing`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <ReceiptTextIcon aria-hidden data-icon="inline-start" />
              Billing
            </Link>
            <Link
              href={`/${slug}/sales/deals/new?customer=${customer.id}`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <PlusIcon aria-hidden data-icon="inline-start" />
              New deal
            </Link>
          </>
        }
      >
        <p className="flex flex-wrap items-center gap-2">
          <Badge variant="outline">{kindLabel(customer.kind)}</Badge>
          {holder && holder.name !== customer.name && <span>Held by {holder.name}</span>}
        </p>
        <div className="pt-1">
          <RecordTags workspaceId={workspaceId} record={record} />
        </div>
      </PageHeader>
      <div className="flex flex-col gap-10">
        <SettingsSection {...detailsSection}>
          <FactList
            facts={[
              ["Held by", contactLink(customer.contact_id, "A contact no longer here")],
              ["Kind", kindLabel(customer.kind)],
              ["Currency", customer.currency ? currencyLabel(customer.currency) : "Not set"],
              ["Owner", ownerName(owners, customer.owner_id)],
              ["Added", <LocalTime key="added" value={customer.created_at} />],
            ]}
          />
        </SettingsSection>
        {places.ok ? (
          <SettingsSection
            {...placesSection}
            action={<PlaceDialog workspaceId={workspaceId} customerId={customer.id} defaultCountry={lastCountry} />}
          >
            {places.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No places yet</EmptyTitle>
                  <EmptyDescription>
                    Add the homes, offices or sites where work happens for {customer.name}, with notes for whoever goes
                    there.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="Places">
                {places.data.map((p) => {
                  const titleId = `place-${p.id}-title`;
                  return (
                    <ListRow
                      key={p.id}
                      icon={<MapPinIcon />}
                      title={
                        <span id={titleId} className="min-w-0 wrap-break-word">
                          {p.label}
                        </span>
                      }
                      description={
                        <>
                          <span className="block wrap-break-word">{addressLine(p.address)}</span>
                          {p.notes && <span className="block wrap-break-word whitespace-pre-line">{p.notes}</span>}
                        </>
                      }
                      actions={
                        <>
                          <PlaceDialog workspaceId={workspaceId} customerId={customer.id} place={p} titleId={titleId} />
                          <RemoveButton
                            id={`place-${p.id}-remove`}
                            titleId={titleId}
                            sectionId={placesSection.id}
                            title={`Remove ${p.label}?`}
                            description={`It's taken off ${customer.name}'s places.`}
                            done="The place is removed"
                            remove={removePlace.bind(null, workspaceId, customer.id, p.id)}
                          />
                        </>
                      }
                    />
                  );
                })}
              </SettingsList>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Its places can't be loaded just now" requestId={places.requestId} />
        )}
        {roles.ok ? (
          <SettingsSection
            {...rolesSection}
            action={<RoleDialog workspaceId={workspaceId} customerId={customer.id} customerName={customer.name} />}
          >
            {roles.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>Nobody acts for it yet</EmptyTitle>
                  <EmptyDescription>
                    Add the people you deal with there: who to talk to first, who pays, who approves work.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="People">
                {roles.data.map((r) => {
                  const titleId = `role-${r.id}-title`;
                  const name = contacts.get(r.contact_id)?.name ?? "A contact no longer here";
                  return (
                    <ListRow
                      key={r.id}
                      icon={<UserRoundIcon />}
                      title={
                        <>
                          <span id={titleId} className="min-w-0 wrap-break-word">
                            {contactLink(r.contact_id, name)}
                          </span>
                          <Badge variant="secondary">{roleLabel(r.role)}</Badge>
                        </>
                      }
                      description={
                        <>
                          Since <LocalTime value={r.created_at} />
                        </>
                      }
                      actions={
                        <RemoveButton
                          id={`role-${r.id}-remove`}
                          titleId={titleId}
                          sectionId={rolesSection.id}
                          title={`Remove ${name} as ${roleLabel(r.role).toLowerCase()}?`}
                          description={`They stay in your contacts, and keep any other role they hold.`}
                          done="The role is removed"
                          remove={removeRole.bind(null, workspaceId, customer.id, r.id)}
                        />
                      }
                    />
                  );
                })}
              </SettingsList>
            )}
          </SettingsSection>
        ) : (
          <LoadError title="Its people can't be loaded just now" requestId={roles.requestId} />
        )}
        {deals.ok ? (
          <SettingsSection {...dealsSection}>
            {deals.data.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No deals yet</EmptyTitle>
                  <EmptyDescription>
                    When something&apos;s being sold to {customer.name}, its deal is listed here.
                  </EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <SettingsList label="Deals">
                {deals.data.map((d) => (
                  <ListRow
                    key={d.id}
                    icon={<HandshakeIcon />}
                    title={
                      <Link
                        href={`/${slug}/sales/deals/${d.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {d.name}
                      </Link>
                    }
                    description={[
                      d.value ? formatMoney(d.value) : "No value yet",
                      d.expected_close_on ? `closes ${formatDay(d.expected_close_on)}` : undefined,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  />
                ))}
              </SettingsList>
            )}
          </SettingsSection>
        ) : (
          deals.status !== 404 && <LoadError title="Its deals can't be loaded just now" requestId={deals.requestId} />
        )}
        <CustomerAgreements slug={slug} workspaceId={workspaceId} customer={customer} />
        <CustomerJobs slug={slug} workspaceId={workspaceId} customer={customer} />
        <CustomerInvoices slug={slug} workspaceId={workspaceId} customer={customer} />
        <MessagesTimeline
          workspaceId={workspaceId}
          contactIds={[customer.contact_id, ...(roles.ok ? roles.data.map((r) => r.contact_id) : [])]}
          names={new Map([...contacts].map(([id, c]) => [id, c.name]))}
          sectionId="customer-messages"
          empty={`Email and texts sent to ${customer.name} and the people who act for it are listed here.`}
        />
        <RecordFiles
          record={{ workspaceId, object: "customers.customer", recordId: customer.id }}
          name={customer.name}
        />
        <RecordLife workspaceId={workspaceId} record={record} />
        <DeleteRecord
          noun="customer"
          name={customer.name}
          consequence="It's gone from the workspace's lists, with its places and roles. Its contacts and deals stay."
          remove={deleteCustomer.bind(null, slug, workspaceId, customer.id)}
        />
      </div>
    </>
  );
}
