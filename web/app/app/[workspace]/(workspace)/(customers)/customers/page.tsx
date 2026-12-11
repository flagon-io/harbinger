import { Building2Icon, PlusIcon, UserRoundIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyContent, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@harbinger/ui/components/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { contactFilter, kindLabel, listQuery } from "@/lib/contacts";
import type { Customer } from "@/lib/customers";
import { otherCurrency } from "@/lib/money";
import { signedOut } from "@/lib/result";
import { cursorOf } from "@/lib/when";

import { contactsById, memberMap, recordPath } from "@/app/[workspace]/(workspace)/_crm/data";
import { ownerName } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { RecordFilter } from "@/app/[workspace]/(workspace)/_crm/record-filter";
import { allCustomersSection, customersIntro } from "./customers-sections";

export const metadata: Metadata = { title: "Customers" };

// The workspace's customers (GET /workspaces/{id}/customers), by name, a page at a time: each with who holds it, what
// it's billed in and who owns it, linking to its page. A search narrows them by name. Every member sees and adds them.
// The layout has already turned away anyone who isn't in the workspace.
export default async function CustomersPage({ params, searchParams }: PageProps<"/[workspace]/customers">) {
  const [{ workspace: slug }, { cursor, q }] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id } = workspace.data;
  const filter = contactFilter(q, undefined);
  const page = typeof cursor === "string" && cursor !== "" ? cursor : undefined;
  const res = await api<Customer[]>("GET", `${recordPath(id, "customers")}${listQuery(filter, page)}`);
  if (signedOut(res)) {
    return toSignIn();
  }
  const [holders, owners] = res.ok
    ? await Promise.all([
        contactsById(
          id,
          res.data.map((c) => c.contact_id),
        ),
        memberMap(id),
      ])
    : [new Map(), new Map()];
  const base = `/${slug}/customers`;
  return (
    <>
      <PageHeader title="Customers">
        <p>{customersIntro}</p>
      </PageHeader>
      {res.ok ? (
        <SettingsSection
          {...allCustomersSection}
          action={
            <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
              <PlusIcon aria-hidden data-icon="inline-start" />
              New customer
            </Link>
          }
        >
          <RecordFilter
            action={base}
            label="Customers"
            name="Search customers by name"
            placeholder="Name"
            value={filter.q}
          />
          {res.data.length === 0 && !page ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>{filter.q ? "No customer matches" : "No customers yet"}</EmptyTitle>
                <EmptyDescription>
                  {filter.q
                    ? "No customer's name has what you typed. Try fewer letters, or clear the search."
                    : "A customer is an account you bill, held by a person or an organization from your contacts."}
                </EmptyDescription>
              </EmptyHeader>
              {!filter.q && (
                <EmptyContent>
                  <Link href={`${base}/new`} className={buttonVariants({ variant: "outline", size: "sm" })}>
                    <PlusIcon aria-hidden data-icon="inline-start" />
                    New customer
                  </Link>
                </EmptyContent>
              )}
            </Empty>
          ) : (
            <SettingsList label="Customers">
              {res.data.map((c) => {
                const holder = holders.get(c.contact_id);
                const held = holder && holder.name !== c.name ? `Held by ${holder.name}` : kindLabel(c.kind);
                return (
                  <ListRow
                    key={c.id}
                    icon={c.kind === "person" ? <UserRoundIcon /> : <Building2Icon />}
                    title={
                      <>
                        <Link
                          href={`${base}/${c.id}`}
                          className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                        >
                          {c.name}
                        </Link>
                        {otherCurrency(c.currency) && <Badge variant="outline">{c.currency}</Badge>}
                      </>
                    }
                    description={
                      <>
                        {held}
                        {c.owner_id && <> · Owned by {ownerName(owners, c.owner_id)}</>}
                      </>
                    }
                  />
                );
              })}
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
        <LoadError title="The customers can't be loaded just now" requestId={res.requestId} />
      )}
    </>
  );
}
