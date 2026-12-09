import Link from "next/link";

import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

// Inside a workspace's frame, which has its own main: the shell stays, and the 404 offers the ways on from there.
export default function NotFoundInAFrame() {
  return (
    <NotFound
      landmark={false}
      showPath={false}
      description="It may have moved, or it isn't yours to see. The rest of this workspace is right where you left it."
      actions={
        <Link href="/design-system/components/not-found" className={buttonVariants()}>
          Workspace home
        </Link>
      }
      links={[
        {
          href: "/design-system/components/not-found",
          label: "Your workspaces",
          description: "Every workspace you're in.",
        },
        {
          href: "/design-system/components/not-found",
          label: "Settings",
          description: "Your account, across them all.",
        },
      ]}
      linksLabel="Elsewhere in Harbinger"
    />
  );
}
