import { RepeatIcon } from "lucide-react";
import Link from "next/link";

import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api } from "@/lib/api";
import { type Agreement, formatPrice, howOften } from "@/lib/agreements";

import { agreementsPath, query } from "./data";
import { AgreementStatusBadge } from "./status-badge";

export const customerAgreementsSection = {
  id: "customer-agreements",
  title: "Agreements",
  description: "The recurring work agreed with this customer, newest first.",
};

// A customer's agreements (GET .../agreements?customer_id=), on the customer's page: each with what's done, how often
// and for how much, and where it stands. Nothing when the workspace hasn't installed Agreements, which answers 404.
export async function CustomerAgreements({
  slug,
  workspaceId,
  customer,
}: {
  slug: string;
  workspaceId: string;
  customer: { id: string; name: string };
}) {
  const res = await api<Agreement[]>(
    "GET",
    `${agreementsPath(workspaceId)}${query({ customer_id: customer.id, limit: 25 })}`,
  );
  if (!res.ok) {
    return res.status === 404 ? null : (
      <LoadError title="Its agreements can't be loaded just now" requestId={res.requestId} />
    );
  }
  return (
    <SettingsSection
      {...customerAgreementsSection}
      action={
        <Link
          href={`/${slug}/agreements/new?customer_id=${customer.id}`}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          New agreement
        </Link>
      }
    >
      {res.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No agreements yet</EmptyTitle>
            <EmptyDescription>
              When {customer.name} signs up for recurring work, it&apos;s listed here.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <SettingsList label="Agreements">
          {res.data.map((a) => (
            <ListRow
              key={a.id}
              icon={<RepeatIcon />}
              title={
                <>
                  <Link
                    href={`/${slug}/agreements/${a.id}`}
                    className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                  >
                    {a.service.name}
                  </Link>
                  <AgreementStatusBadge status={a.status} />
                </>
              }
              description={`${howOften(a.recurrence.rule)} · ${formatPrice(a.price)}`}
            />
          ))}
        </SettingsList>
      )}
    </SettingsSection>
  );
}
