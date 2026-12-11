import { GaugeIcon } from "lucide-react";
import type { Metadata } from "next";
import Form from "next/form";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, currentUser, toSignIn, workspaceBySlug } from "@/lib/api";
import { canChange, type CardValue, chosenDashboard, type Dashboard, dashboardsPath } from "@/lib/reports";
import { signedOut } from "@/lib/result";

import { DashboardCards } from "../reports/dashboard-cards";
import { dashboardsLine } from "../reports/reports-sections";
import { ManageDashboard } from "./manage-dashboard";
import { NewDashboardDialog } from "./new-dashboard-dialog";

export const metadata: Metadata = { title: "Dashboards" };

// The workspace's dashboards (GET /workspaces/{id}/dashboards): its default, which every workspace has, and the
// signed-in member's own, one shown at a time (?dashboard=, the default unless it says), its cards' numbers asked for
// at once (GET .../card-values). Anyone may make dashboards of their own; their own they rename and delete, and the
// default its managers rename. The layout has already turned away anyone who isn't in the workspace.
export default async function DashboardsPage({ params, searchParams }: PageProps<"/[workspace]/dashboards">) {
  const [{ workspace: slug }, search] = await Promise.all([params, searchParams]);
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const [res, user] = await Promise.all([api<Dashboard[]>("GET", `${dashboardsPath(id)}?limit=100`), currentUser()]);
  if (signedOut(res)) {
    return toSignIn();
  }
  const asked = typeof search.dashboard === "string" ? search.dashboard : undefined;
  const shown = res.ok ? chosenDashboard(res.data, asked) : undefined;
  const values = shown ? await api<CardValue[]>("GET", dashboardsPath(id, shown.id, "card-values")) : undefined;
  return (
    <>
      <PageHeader title="Dashboards" actions={res.ok && <NewDashboardDialog slug={slug} workspaceId={id} />}>
        <p>{dashboardsLine}</p>
      </PageHeader>
      {!res.ok ? (
        <LoadError title="The dashboards couldn't be loaded" requestId={res.requestId} />
      ) : !shown ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <GaugeIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No dashboards yet</EmptyTitle>
            <EmptyDescription>Make one of your own from the reports&apos; numbers.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <div className="flex flex-col gap-6">
          {res.data.length > 1 && (
            <Form
              action={`/${slug}/dashboards`}
              aria-label="Choose a dashboard"
              className="flex flex-wrap items-end gap-2"
            >
              <label htmlFor="dashboard-choice" className="sr-only">
                Dashboard
              </label>
              <NativeSelect id="dashboard-choice" name="dashboard" defaultValue={shown.id}>
                {res.data.map((d) => (
                  <NativeSelectOption key={d.id} value={d.id}>
                    {d.is_default ? `${d.name} (the workspace's)` : d.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <Button type="submit" variant="outline">
                Show
              </Button>
            </Form>
          )}
          <SettingsSection
            id="dashboard"
            title={shown.name}
            description={
              shown.is_default
                ? "The workspace's dashboard, the same for everyone in it."
                : "Your own: only you see it."
            }
            action={
              canChange(shown, user?.id, role !== "member") && (
                <div className="flex flex-wrap gap-2">
                  <ManageDashboard
                    slug={slug}
                    workspaceId={id}
                    dashboardId={shown.id}
                    version={shown.version}
                    name={shown.name}
                    deletable={!shown.is_default}
                  />
                </div>
              )
            }
          >
            {values && !values.ok ? (
              <LoadError title="The dashboard's numbers couldn't be loaded" requestId={values.requestId} />
            ) : shown.cards.length === 0 ? (
              <Empty className="border">
                <EmptyHeader>
                  <EmptyTitle>No cards</EmptyTitle>
                  <EmptyDescription>This dashboard has no numbers on it yet.</EmptyDescription>
                </EmptyHeader>
              </Empty>
            ) : (
              <DashboardCards cards={shown.cards} values={values?.ok ? values.data : []} headingLevel={3} />
            )}
          </SettingsSection>
        </div>
      )}
    </>
  );
}
