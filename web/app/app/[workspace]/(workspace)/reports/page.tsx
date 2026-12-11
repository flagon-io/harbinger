import { ChartColumnIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Empty, EmptyDescription, EmptyHeader, EmptyMedia, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn, workspaceBySlug } from "@/lib/api";
import { type ReportDefinition, reportsPath } from "@/lib/reports";
import { signedOut } from "@/lib/result";

import { reportsLine } from "./reports-sections";

export const metadata: Metadata = { title: "Reports" };

// The workspace's reports (GET /workspaces/{id}/reports), for every member: each a card with what it answers and the
// numbers it gives, linking to its page, where it's filtered, drawn and downloaded. A report whose source isn't built
// yet is listed all the same, saying so, with nowhere to go. The layout has already turned away anyone who isn't in
// the workspace.
export default async function ReportsPage({ params }: PageProps<"/[workspace]/reports">) {
  const { workspace: slug } = await params;
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return null;
  }
  const res = await api<ReportDefinition[]>("GET", reportsPath(workspace.data.id));
  if (signedOut(res)) {
    return toSignIn();
  }
  return (
    <>
      <PageHeader title="Reports">
        <p>{reportsLine}</p>
      </PageHeader>
      {!res.ok ? (
        <LoadError title="The reports couldn't be loaded" requestId={res.requestId} />
      ) : res.data.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <ChartColumnIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No reports yet</EmptyTitle>
            <EmptyDescription>Reports appear here as the apps they read from are built.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <ul className="grid gap-4 md:grid-cols-2" aria-label="Reports">
          {res.data.map((r) => (
            <li key={r.key} className="flex">
              <Card className="flex-1">
                <CardHeader>
                  <CardTitle>
                    <h2>{r.name}</h2>
                  </CardTitle>
                  <CardDescription>{r.description}</CardDescription>
                  <CardAction>
                    {r.available ? (
                      <Link
                        href={`/${slug}/reports/${r.key}`}
                        className={buttonVariants({ variant: "outline", size: "sm" })}
                        aria-label={`Open ${r.name}`}
                      >
                        Open
                      </Link>
                    ) : (
                      <StatusBadge tone="pending">Not yet</StatusBadge>
                    )}
                  </CardAction>
                </CardHeader>
                <CardContent className="text-sm text-muted-foreground">
                  {r.available ? <p>{r.measures.map((m) => m.label).join(", ")}</p> : <p>{r.unavailable_reason}</p>}
                </CardContent>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
