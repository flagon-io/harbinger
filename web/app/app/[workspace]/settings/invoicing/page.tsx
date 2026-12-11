import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { formatPercent, type InvoicingSettings, rateWhere, type TaxRate } from "@/lib/invoicing";
import { signedOut } from "@/lib/result";
import { reaches } from "@/lib/workspaces";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { MembersOnly } from "../../members-only";
import { AddTaxRate, RemoveTaxRate, TermsForm } from "./invoicing-controls";
import { InvoicingHeader, ratesSection, termsSection } from "./invoicing-header";

export const metadata: Metadata = { title: "Invoicing" };

// The workspace's invoicing settings (GET /workspaces/{id}/invoicing-settings) and its tax rates (GET .../tax-rates):
// every member sees them, as the API shows them; its owners and admins change them. For its members only
// (MembersOnly, inside the page, so its loading.tsx stands in while that's asked).
export default function InvoicingSettingsPage({ params }: PageProps<"/[workspace]/settings/invoicing">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <InvoicingSettingsBody slug={slug} />
    </MembersOnly>
  );
}

async function InvoicingSettingsBody({ slug: asked }: { slug: Promise<string> }) {
  const slug = await asked;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const manage = reaches(role, "managers");
  // Every rate on one page: a workspace has a rate a place it works in, a few hundred at most.
  const [settings, rates] = await Promise.all([
    api<InvoicingSettings>("GET", apiPath(id, "invoicing-settings")),
    api<TaxRate[]>("GET", `${apiPath(id, "tax-rates")}?limit=100`),
  ]);
  if (signedOut(settings)) {
    return toSignIn();
  }
  return (
    <>
      <InvoicingHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection {...termsSection}>
          {settings.ok ? (
            <TermsForm workspaceId={id} settings={settings.data} manage={manage} />
          ) : (
            <LoadError title="The terms can't be loaded just now" requestId={settings.requestId} />
          )}
        </SettingsSection>
        <SettingsSection {...ratesSection} action={manage && <AddTaxRate workspaceId={id} />}>
          {!rates.ok ? (
            <LoadError title="The tax rates can't be loaded just now" requestId={rates.requestId} />
          ) : rates.data.length === 0 ? (
            <Empty className="border">
              <EmptyHeader>
                <EmptyTitle>No tax rates yet</EmptyTitle>
                <EmptyDescription>
                  Add the rate for each place the workspace works in, a rate of 0 where none is charged: until then,
                  lines there aren&apos;t taxed, and say no rate is on file.
                </EmptyDescription>
              </EmptyHeader>
            </Empty>
          ) : (
            <div className="rounded-lg border">
              <Table aria-label="Tax rates">
                <TableHeader>
                  <TableRow>
                    <TableHead scope="col">Label</TableHead>
                    <TableHead scope="col">Where</TableHead>
                    <TableHead scope="col">Tax code</TableHead>
                    <TableHead scope="col" className="text-right">
                      Rate
                    </TableHead>
                    {manage && (
                      <TableHead scope="col">
                        <span className="sr-only">Actions</span>
                      </TableHead>
                    )}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rates.data.map((r) => {
                    const name = r.label || `${rateWhere(r)} ${formatPercent(r.percent)}`;
                    return (
                      <TableRow key={r.id}>
                        <TableCell className="font-medium whitespace-normal">{r.label || "—"}</TableCell>
                        <TableCell>{rateWhere(r)}</TableCell>
                        <TableCell className="text-muted-foreground">{r.tax_code || "Any"}</TableCell>
                        <TableCell className="text-right tabular-nums">{formatPercent(r.percent)}</TableCell>
                        {manage && (
                          <TableCell className="text-right">
                            <RemoveTaxRate workspaceId={id} rateId={r.id} name={name} />
                          </TableCell>
                        )}
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            </div>
          )}
        </SettingsSection>
      </div>
    </>
  );
}
