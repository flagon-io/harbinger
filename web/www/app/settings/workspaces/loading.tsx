import { SectionSkeleton, SettingsSkeleton } from "../_settings/settings-header";

// Your workspaces while they load: the header's two lines, then the section with its button and two rows.
export default function Loading() {
  return (
    <SettingsSkeleton lines={2}>
      <SectionSkeleton rows={2} action />
    </SettingsSkeleton>
  );
}
