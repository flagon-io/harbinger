import Link from "next/link";

import { NotFound } from "@harbinger/ui/components/not-found";
import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { forWorkspaceMode, singleWorkspace } from "@/lib/workspace-mode";

// Your settings' 404, in their sidebar: an address under them that matches no page, or a session or a token that isn't
// there (or isn't yours: the same words). The layout sends anyone signed out to sign in first.
export default function SettingsNotFound() {
  return (
    <NotFound
      landmark={false}
      description="It may have moved, or it's gone: a session that ended, a token that was deleted."
      actions={
        <Link href="/settings/profile" className={buttonVariants()}>
          Your settings
        </Link>
      }
      links={forWorkspaceMode(
        [
          { href: "/settings/sessions", label: "Sessions", description: "Where you're signed in." },
          { href: "/settings/tokens", label: "Tokens", description: "What can use the API as you." },
          { href: "/settings/workspaces", label: "Your workspaces", description: "Every workspace you're in." },
        ],
        singleWorkspace(),
      )}
      linksLabel="Elsewhere in settings"
    />
  );
}
