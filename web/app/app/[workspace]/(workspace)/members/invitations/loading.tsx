import { SkeletonText } from "@harbinger/ui/components/loading";
import { SettingsSection } from "@harbinger/ui/components/settings-section";

import { PageHeader } from "@harbinger/ui/components/page-header";
import { ButtonSkeleton, ListSkeleton, SettingsLoading } from "@/app/(account)/settings/_settings/settings-header";

// The invitations while they load, as an owner or admin sees them: the page's title, its line (which names the
// workspace) in its type, and the section in its words with the invite button and two rows, each to resend and revoke.
export default function Loading() {
  return (
    <SettingsLoading
      header={
        <PageHeader title="Invitations">
          <SkeletonText className="w-full" />
          <SkeletonText className="w-1/2 sm:hidden" />
        </PageHeader>
      }
    >
      <SettingsSection
        id="invitations"
        title="Waiting for an answer"
        description="Each works for 7 days from when it was last sent."
        action={<ButtonSkeleton className="w-32" />}
      >
        <ListSkeleton
          label="Invitations"
          rows={[
            ["w-20", "w-18"],
            ["w-20", "w-18"],
          ]}
          wrap="description"
        />
      </SettingsSection>
    </SettingsLoading>
  );
}
