import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ListSkeleton, SettingsLoading, TitleSkeleton } from "@/app/(account)/settings/_settings/settings-header";

import { fieldsSection } from "../object-sections";

// An object while it loads: its name (the API's) and its key's line, and its fields' section in its words with three
// rows, each a field's name and its type.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title={<TitleSkeleton />}>
          <SkeletonText className="w-2/3" />
        </PageHeader>
      }
    >
      <SettingsSection {...fieldsSection}>
        <ListSkeleton label="Fields" rows={[[], [], []]} />
      </SettingsSection>
    </SettingsLoading>
  );
}
