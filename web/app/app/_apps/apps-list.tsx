import { BlocksIcon, PlusIcon } from "lucide-react";
import Link from "next/link";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@harbinger/ui/components/ui/empty";

import { ListRow, Pager, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { LoadError } from "@/app/(account)/settings/_settings/load-error";
import { api, toSignIn } from "@/lib/api";
import { type App, appState, visibilityLabel } from "@/lib/apps";
import { signedOut } from "@/lib/result";
import { cursorOf, listPath } from "@/lib/when";

import { appsSection } from "./app-sections";

/**
 * A workspace's apps (GET /workspaces/{id}/apps), the newest first, a page at a time: each its name, its slug, whether
 * it's published and where it may be installed, linking to its own page.
 */
export async function AppsList({ workspaceId, base, cursor }: { workspaceId: string; base: string; cursor?: string }) {
  const res = await api<App[]>("GET", listPath(`/workspaces/${encodeURIComponent(workspaceId)}/apps`, cursor));
  if (signedOut(res)) {
    return toSignIn();
  }
  if (!res.ok) {
    return <LoadError title="The apps can't be loaded just now" requestId={res.requestId} />;
  }
  const next = cursorOf(res.next);
  const empty = res.data.length === 0 && !cursor && !next;
  const register = (
    <Link href={`${base}/new`} className={buttonVariants({ size: "sm" })}>
      <PlusIcon aria-hidden data-icon="inline-start" />
      Register an app
    </Link>
  );
  return (
    <SettingsSection {...appsSection} action={!empty && register}>
      {empty ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <BlocksIcon aria-hidden />
            </EmptyMedia>
            <EmptyTitle>No apps yet</EmptyTitle>
            <EmptyDescription>
              An app can let people sign in with their Harbinger account and act as them, with what they agree to, or be
              installed on a workspace and act as itself. Register one to get its client ID.
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Link href={`${base}/new`} className={buttonVariants()}>
              Register your first app
            </Link>
          </EmptyContent>
        </Empty>
      ) : (
        <SettingsList label="Apps">
          {res.data.map((app) => (
            <ListRow
              key={app.id}
              icon={<BlocksIcon />}
              title={
                <>
                  <Link
                    href={`${base}/${app.id}`}
                    className="font-medium text-foreground underline-offset-4 hover:underline"
                  >
                    {app.name}
                  </Link>
                  <Badge variant={app.current_version ? "secondary" : "outline"}>
                    {app.current_version ? "Published" : "Draft"}
                  </Badge>
                  <Badge variant="outline">{app.visibility === "public" ? "Public" : "Private"}</Badge>
                  {app.status === "suspended" && <Badge variant="destructive">Suspended</Badge>}
                </>
              }
              description={
                <>
                  <code className="font-mono text-xs">{app.slug}</code> · {appState(app)} ·{" "}
                  {visibilityLabel(app.visibility)}
                </>
              }
            />
          ))}
        </SettingsList>
      )}
      <Pager base={base} cursor={cursor} next={next} />
    </SettingsSection>
  );
}
