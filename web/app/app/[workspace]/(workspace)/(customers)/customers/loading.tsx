import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { allCustomersSection, customersIntro } from "./customers-sections";

// The customers while they load: the page's title and line, and the section in its words with the New customer
// button, the search, and three rows, each a customer's name and its line.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Customers">
          <p>{customersIntro}</p>
        </PageHeader>
      }
    >
      <SettingsSection {...allCustomersSection} action={<ButtonSkeleton className="w-36" />}>
        <div className="flex gap-2">
          <Skeleton className="h-9 flex-1 sm:max-w-xs" />
          <Skeleton className="h-9 w-24" />
        </div>
        <ListSkeleton label="Customers" rows={[[], [], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
