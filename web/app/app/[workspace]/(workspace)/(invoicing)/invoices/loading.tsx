import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsHeader, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { agingSection, allInvoicesSection, invoicesIntro } from "./invoices-sections";

// The invoices while they load: the page's title and line, what's owed by how late, and the list's section in its
// words with its buttons, the views and the search, and the table's rows.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <SettingsHeader title="Invoices">
          <p>{invoicesIntro}</p>
        </SettingsHeader>
      }
    >
      <SettingsSection {...agingSection}>
        <Skeleton className="h-20 w-full rounded-lg" />
      </SettingsSection>
      <SettingsSection
        {...allInvoicesSection}
        action={
          <div className="flex gap-2">
            <ButtonSkeleton className="w-44" />
            <ButtonSkeleton className="w-32" />
          </div>
        }
      >
        <div className="flex flex-col gap-3 lg:flex-row lg:justify-between">
          <div className="flex gap-1">
            <Skeleton className="h-8 w-12" />
            <Skeleton className="h-8 w-14" />
            <Skeleton className="h-8 w-14" />
            <Skeleton className="h-8 w-18" />
          </div>
          <div className="flex gap-2">
            <Skeleton className="h-9 flex-1 sm:w-64 sm:flex-none" />
            <Skeleton className="h-9 w-24" />
          </div>
        </div>
        <div className="flex flex-col rounded-lg border">
          {Array.from({ length: 4 }, (_, i) => (
            <div key={i} className="flex gap-4 border-b px-2 py-3 last:border-b-0">
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-4 flex-1" />
              <Skeleton className="h-4 w-20" />
            </div>
          ))}
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
