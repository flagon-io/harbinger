import { SectionSkeleton, SettingsSkeleton } from "../_settings/settings-header";

// Sessions while they load: the header's two lines, then the section with its button and two rows (this browser,
// and most people's one other).
export default function Loading() {
  return (
    <SettingsSkeleton lines={2}>
      <SectionSkeleton rows={2} action />
    </SettingsSkeleton>
  );
}
