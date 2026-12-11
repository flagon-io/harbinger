import { FlaskConicalIcon, PencilLineIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";
import { jurisdictionsOf, regulatedProducts } from "@/app/_records/data";
import { ProductsAppliedForm } from "@/app/_records/products-applied-form";
import { addressLine } from "@/lib/agreements";
import { api, currentUser, toSignIn, workspaceBySlug } from "@/lib/api";
import {
  type ApplicationRecord,
  appliedAtOf,
  chainOf,
  formatApplied,
  formatQuantity,
  recordsPath,
} from "@/lib/application-records";
import { signedOut } from "@/lib/result";

import { chainSection, recordSection } from "../records-sections";

export const metadata: Metadata = { title: "Application record" };

// One application record (GET /workspaces/{id}/application-records/{recordId}), as it was recorded and never changed:
// the product and what identifies it, how much, at what rate over what area, against what and how, where at the place,
// the weather, when and in what zone, by whom under what license, for whom and where, with the device's time and
// place beside the server's. Under it, its chain of corrections, the newest first. The latest of a chain is corrected
// here (Correct records a new record naming it); an older one links to its newest correction instead.
export default async function ApplicationRecordPage({
  params,
}: PageProps<"/[workspace]/application-records/[recordId]">) {
  const { workspace: slug, recordId } = await params;
  if (!isTypeId(idPrefixes.applicationRecord, recordId)) {
    notFound();
  }
  const [workspace, user] = await Promise.all([workspaceBySlug(slug), currentUser()]);
  if (!workspace.ok || !user) {
    return null;
  }
  const { id } = workspace.data;
  const res = await api<ApplicationRecord>("GET", recordsPath(id, recordId));
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok && res.status === 404) {
    notFound();
  }
  if (!res.ok) {
    return <LoadError title="This record can't be loaded just now" requestId={res.requestId} />;
  }
  const r = res.data;
  const [chain, products, jurisdictions] = await Promise.all([
    chainOf(r, async (prior) => {
      const got = await api<ApplicationRecord>("GET", recordsPath(id, prior));
      return got.ok ? got.data : undefined;
    }),
    regulatedProducts(id),
    jurisdictionsOf(id),
  ]);
  const context = {
    workspaceId: id,
    products,
    jurisdictions,
    applicator: { id: user.id, name: user.name ?? user.email },
  };
  return (
    <>
      <SettingsHeader title={r.product.name}>
        <p>
          {formatQuantity(r.amount)} applied {formatApplied(r)}, by {r.applicator.name}.
        </p>
      </SettingsHeader>
      <SettingsSection
        {...recordSection}
        action={
          r.corrected_by_id ? (
            <Link
              href={`/${slug}/application-records/${r.corrected_by_id}`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              See its correction
            </Link>
          ) : (
            <ProductsAppliedForm
              context={context}
              at={appliedAtOf(r)}
              label={r.customer.name || r.product.name}
              correcting={r}
              size="sm"
              trigger={
                <>
                  <PencilLineIcon aria-hidden data-icon="inline-start" />
                  Correct
                </>
              }
            />
          )
        }
      >
        {r.corrected_by_id && (
          <p className="text-sm text-muted-foreground">
            A later record corrects this one: it&apos;s kept as it was, and reports show the correction.
          </p>
        )}
        <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-[max-content_1fr]">
          <Row term="Product">
            {r.product.name}
            {r.product.registration_number && <> · Registration number {r.product.registration_number}</>}
            {r.product.active_ingredient && <> · {r.product.active_ingredient}</>}
          </Row>
          <Row term="Amount">{formatQuantity(r.amount)}</Row>
          {r.rate && <Row term="Rate">{formatQuantity(r.rate)}</Row>}
          {r.area && <Row term="Area treated">{formatQuantity(r.area)}</Row>}
          {r.target && <Row term="Target">{r.target}</Row>}
          {r.method && <Row term="Method">{r.method}</Row>}
          {r.location && <Row term="Where at the place">{r.location}</Row>}
          <Row term="Weather">{weather(r) || "Not recorded"}</Row>
          <Row term="Applied">{formatApplied(r)}</Row>
          <Row term="Applicator">
            {r.applicator.name}
            {r.applicator.license_number && <> · License {r.applicator.license_number}</>}
          </Row>
          {r.customer.name && <Row term="Customer">{r.customer.name}</Row>}
          {r.place.address && <Row term="Place">{addressLine(r.place.address)}</Row>}
          <Row term="Jurisdiction">{r.jurisdiction}</Row>
          {r.notes && <Row term="Notes">{r.notes}</Row>}
          <Row term="Recorded">
            {new Date(r.recorded.at).toISOString().replace(/\.\d{3}Z$/, "Z")} by the device
            {r.recorded.point && (
              <>
                {" "}
                at {r.recorded.point.latitude}, {r.recorded.point.longitude}
              </>
            )}
            ; received {new Date(r.received_at).toISOString().replace(/\.\d{3}Z$/, "Z")}
          </Row>
        </dl>
      </SettingsSection>
      {chain.length > 1 || r.corrected_by_id ? (
        <SettingsSection {...chainSection}>
          <SettingsList label="Corrections">
            {chain.map((c, i) => (
              <ListRow
                key={c.id}
                icon={<FlaskConicalIcon />}
                title={
                  <>
                    {c.id === r.id ? (
                      <span className="min-w-0 wrap-break-word">This record</span>
                    ) : (
                      <Link
                        href={`/${slug}/application-records/${c.id}`}
                        className="min-w-0 wrap-break-word underline-offset-4 hover:underline"
                      >
                        {i === chain.length - 1 ? "First recorded" : "Correction"}
                      </Link>
                    )}
                    {i === 0 && !c.corrected_by_id && <Badge variant="secondary">Latest</Badge>}
                  </>
                }
                description={`${formatQuantity(c.amount)} · received ${new Date(c.received_at).toISOString().slice(0, 16).replace("T", " ")} UTC${c.notes ? ` · ${c.notes}` : ""}`}
              />
            ))}
          </SettingsList>
        </SettingsSection>
      ) : null}
    </>
  );
}

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <>
      <dt className="font-medium text-muted-foreground">{term}</dt>
      <dd className="min-w-0 wrap-break-word">{children}</dd>
    </>
  );
}

/** The weather in words: "62 °F, wind 5 mph from NW, Clear". */
function weather(r: ApplicationRecord): string {
  const w = r.weather;
  const wind = w.wind_speed
    ? `wind ${w.wind_speed.value} ${w.wind_speed.unit}${w.wind_direction ? ` from ${w.wind_direction}` : ""}`
    : w.wind_direction
      ? `wind from ${w.wind_direction}`
      : "";
  return [w.temperature && `${w.temperature.value} °${w.temperature.unit}`, wind, w.conditions]
    .filter(Boolean)
    .join(", ");
}
