import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

import { allContactsSection, contactsIntro } from "./contacts-sections";

// The contacts while they load: the page's title and line, and the section in its words with the New contact button,
// the search and the views, and three rows, each a contact's name and its line.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Contacts">
          <p>{contactsIntro}</p>
        </PageHeader>
      }
    >
      <SettingsSection {...allContactsSection} action={<ButtonSkeleton className="w-32" />}>
        <div className="flex flex-col gap-3">
          <div className="flex gap-2">
            <Skeleton className="h-9 flex-1 sm:max-w-xs" />
            <Skeleton className="h-9 w-24" />
          </div>
          <div className="flex gap-1">
            <ButtonSkeleton className="w-20" />
            <ButtonSkeleton className="w-16" />
            <ButtonSkeleton className="w-28" />
          </div>
        </div>
        <ListSkeleton label="Contacts" rows={[[], [], []]} wrap="description" />
      </SettingsSection>
    </SettingsLoading>
  );
}
