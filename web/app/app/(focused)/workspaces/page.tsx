import { ChevronRightIcon, PlusIcon } from "lucide-react";
import type { Metadata } from "next";
import { cookies, headers } from "next/headers";
import Link from "next/link";
import { redirect } from "next/navigation";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Item,
  ItemActions,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@harbinger/ui/components/ui/item";

import { WorkspaceMark } from "@/app/_shell/workspace-mark";
import { currentUser, myWorkspaces, toSignIn } from "@/lib/api";
import { LAST_WORKSPACE_COOKIE, lastFirst, WORKSPACE_PICKER } from "@/lib/last-workspace";
import { landing } from "@/lib/session";
import { singleWorkspace } from "@/lib/workspace-mode";
import { roleLabel } from "@/lib/workspaces";

import { PickerColumn } from "./picker-column";

export const metadata: Metadata = { title: "Choose a workspace" };

// Choosing a workspace: where someone in several lands once signed in (landing), and where the way back to your
// workspaces goes. Yours, every one, each a link into it: its name, its address and your role in it; the one you were
// last in first, and marked so. Under them, making another (/new). Personal, so it's in the focused frame
// (../layout.tsx), outside every workspace's sidebar. In fewer than two, or where the install runs a single workspace,
// there's nothing to choose: it goes where landing would, your workspace or making one.
export default async function WorkspacePicker() {
  const user = await currentUser();
  if (!user) {
    return toSignIn(WORKSPACE_PICKER);
  }
  const all = await myWorkspaces();
  const single = singleWorkspace();
  if (single || all.length < 2) {
    redirect(landing(all, single));
  }
  const { workspaces, last } = lastFirst(all, (await cookies()).get(LAST_WORKSPACE_COOKIE)?.value);
  // The host this page was reached on, so each address reads as the URL it is. Only shown, never trusted.
  const host = (await headers()).get("host") ?? "app.useharbinger.com";
  return (
    <PickerColumn>
      <ul aria-label="Your workspaces" className="flex flex-col gap-2">
        {/* The whole row is the link, named by everything it shows, in the order it's shown: the name first, so it's
            what a screen reader says first and what speaking to it starts with. */}
        {workspaces.map((w) => (
          <li key={w.id}>
            <Item variant="outline" render={<Link href={`/${w.slug}`} />}>
              <ItemMedia>
                <WorkspaceMark name={w.name} />
              </ItemMedia>
              <ItemContent className="min-w-0">
                <ItemTitle className="line-clamp-none">
                  <span className="min-w-0 wrap-break-word">{w.name}</span>
                </ItemTitle>
                <ItemDescription className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="min-w-0 truncate font-mono text-xs">
                    {host}/{w.slug}
                  </span>
                  <Badge variant="secondary">{roleLabel(w.role)}</Badge>
                  {w.slug === last && <Badge variant="outline">Last opened</Badge>}
                </ItemDescription>
              </ItemContent>
              <ItemActions>
                <ChevronRightIcon aria-hidden className="size-4 text-muted-foreground" />
              </ItemActions>
            </Item>
          </li>
        ))}
      </ul>
      <div className="flex justify-center">
        <Link href="/new" className={buttonVariants({ variant: "outline" })}>
          <PlusIcon aria-hidden data-icon="inline-start" />
          New workspace
        </Link>
      </div>
    </PickerColumn>
  );
}
