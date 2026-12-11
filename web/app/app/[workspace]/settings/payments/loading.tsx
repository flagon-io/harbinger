import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { connectSection, PaymentsHeader } from "./payments-header";

// Payments while they load, as an owner sees a workspace with none connected yet: the page's words, and the form's
// choice of provider over its key fields.
export default function Loading() {
  return (
    <SettingsLoading header={<PaymentsHeader />}>
      <SettingsSection {...connectSection}>
        <div className="flex flex-col gap-4 sm:max-w-xl">
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-12 w-full" />
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
