import type { Metadata } from "next";

import { siteName } from "@harbinger/ui/lib/metadata";

import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";

import { StepUpProvider } from "./_settings/step-up";

// "Profile · Your settings · Harbinger": every page's title says whose it is.
export const metadata: Metadata = {
  title: { default: "Your settings", template: `%s · Your settings · ${siteName}` },
};

// Your settings: yours, across every workspace you're in, never one workspace's. In your account's frame
// ((account)/layout.tsx), with, over each page's title, in the brand's signal, that it's yours in every workspace.
// Confirming it's you, for what asks it (StepUpProvider), is mounted here, once.
export default function SettingsLayout({ children }: LayoutProps<"/settings">) {
  return (
    <>
      <p className="mb-2 text-xs font-semibold tracking-widest text-brand uppercase">Yours, in every workspace</p>
      <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
    </>
  );
}
