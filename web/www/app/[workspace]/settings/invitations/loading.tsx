import { SectionSkeleton, SettingsSkeleton } from "@/app/settings/_settings/settings-header";

// The invitations while they load: the header, then the section with its button and rows.
export default function Loading() {
  return (
    <SettingsSkeleton>
      <SectionSkeleton rows={2} action />
    </SettingsSkeleton>
  );
}
