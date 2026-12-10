import { NotFound } from "@harbinger/ui/components/not-found";

import { forWorkspaceMode, singleWorkspace } from "@/lib/workspace-mode";

import { WorkspaceHomeLink } from "./workspace-home-link";

// A workspace's 404, in its sidebar and header, so its member carries on from where they are: an address under it that
// matches no page, or a page's record that isn't there (or is another workspace's: the same words). Only a member
// sees it; the layout gives anyone else the app's own 404. A server component but for the way home, which reads the
// workspace from the address: Next.js sends a not-found with every page under it.
export default function WorkspaceNotFound() {
  return (
    <NotFound
      landmark={false}
      description="It may have moved, or it isn't here to see. The rest of this workspace is right where you left it."
      actions={<WorkspaceHomeLink />}
      links={forWorkspaceMode(
        [
          { href: "/settings/workspaces", label: "Your workspaces", description: "Every workspace you're in." },
          { href: "/settings/profile", label: "Settings", description: "Your profile, security and sessions." },
        ],
        singleWorkspace(),
      )}
      linksLabel="Elsewhere in Harbinger"
    />
  );
}
