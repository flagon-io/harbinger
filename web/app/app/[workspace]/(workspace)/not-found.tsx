"use client";

import Link from "next/link";
import { useParams } from "next/navigation";

import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

// A workspace's 404, in its sidebar and header, so its member carries on from where they are: an address under it that
// matches no page, or a page's record that isn't there (or is another workspace's: the same words). Only a member
// sees it; the layout gives anyone else the app's own 404. The workspace is read from the address, as the sidebar's is.
export default function WorkspaceNotFound() {
  const { workspace } = useParams<{ workspace: string }>();
  const home = `/${workspace}`;
  return (
    <NotFound
      landmark={false}
      description="It may have moved, or it isn't here to see. The rest of this workspace is right where you left it."
      actions={
        <Link href={home} className={buttonVariants()}>
          Workspace home
        </Link>
      }
      links={[
        { href: `${home}/members`, label: "Members", description: "Who's in this workspace." },
        { href: "/settings/workspaces", label: "Your workspaces", description: "Every workspace you're in." },
      ]}
      linksLabel="Elsewhere in Harbinger"
    />
  );
}
