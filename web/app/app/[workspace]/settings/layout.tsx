import { Toaster } from "@harbinger/ui/components/ui/toast";

import { StepUpProvider } from "@/app/(account)/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";

// A workspace's settings, at /<slug>/settings: the workspace's, for its members, never anyone's own (those are at
// /settings). In the workspace's frame ([workspace]/layout.tsx), whose sidebar shows the settings' pages here in
// place of the workspace's, with the way back to the workspace at its top, and whose header shows where you are in
// them, your account at its end as it was. This layout is the page under that header. Each page turns away anyone
// who isn't a member with the workspace's 404 (MembersOnly), inside the page, so its own loading.tsx is what shows
// while that's asked, never a generic page that changes shape twice. Toasts and confirming it's you are mounted here,
// once.
export default function WorkspaceSettingsLayout({ children }: LayoutProps<"/[workspace]/settings">) {
  return (
    <div id="content" className="mx-auto flex w-full max-w-4xl min-w-0 flex-1 flex-col p-4 md:p-8">
      <Toaster>
        <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
      </Toaster>
    </div>
  );
}
