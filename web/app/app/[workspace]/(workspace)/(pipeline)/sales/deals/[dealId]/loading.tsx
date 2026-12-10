import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { ButtonSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { FactsLoading } from "@/app/[workspace]/(workspace)/_crm/form-skeleton";
import { RecordHeader } from "@/app/[workspace]/(workspace)/_crm/record-header";
import { detailsSection, notesSection } from "../../sales-sections";

// A deal while it loads: its name (the API's) and its buttons, its details' rows, and its notes' section in its words
// over the notes' box and their button.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <RecordHeader
          title={<TitleSkeleton />}
          actions={
            <>
              <ButtonSkeleton className="w-28" />
              <ButtonSkeleton className="w-20" />
            </>
          }
        />
      }
    >
      <SettingsSection {...detailsSection}>
        <FactsLoading rows={9} />
      </SettingsSection>
      <SettingsSection {...notesSection}>
        <div className="flex flex-col items-start gap-3">
          <Skeleton className="h-16 w-full" />
          <ButtonSkeleton className="w-28" />
        </div>
      </SettingsSection>
    </SettingsLoading>
  );
}
