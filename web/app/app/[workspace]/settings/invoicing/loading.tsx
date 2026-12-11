import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { InvoicingHeader, ratesSection, termsSection } from "./invoicing-header";

// Invoicing's settings while they load, as an owner sees them: the page's words, the terms' fields, and the tax rates'
// section with its add button and a row.
export default function Loading() {
  return (
    <SettingsLoading header={<InvoicingHeader />}>
      <SettingsSection {...termsSection}>
        <div className="flex flex-col gap-4 sm:max-w-xl">
          <div className="grid gap-4 sm:grid-cols-2">
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </div>
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-64" />
          <Skeleton className="h-5 w-72" />
        </div>
      </SettingsSection>
      <SettingsSection {...ratesSection} action={<ButtonSkeleton className="w-32" />}>
        <Skeleton className="h-20 w-full rounded-lg" />
      </SettingsSection>
    </SettingsLoading>
  );
}
