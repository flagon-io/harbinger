import type { ReactNode } from "react";

import { Toaster } from "@harbinger/ui/components/ui/toast";

import { StepUpProvider } from "@/app/(account)/settings/_settings/step-up";
import { accountOf } from "@/lib/account";
import { currentUser } from "@/lib/api";

// A workspace's teams, and each team's own page: workspace pages, among its people, as wide as a list reads well, and
// with toasts for what a row's actions did, and confirming it's you, which what a team grants asks for, mounted here
// once.
export default function TeamsLayout({ children }: { children: ReactNode }) {
  return (
    <div className="flex w-full max-w-4xl min-w-0 flex-col">
      <Toaster>
        <StepUpProvider account={currentUser().then((user) => user && accountOf(user))}>{children}</StepUpProvider>
      </Toaster>
    </div>
  );
}
