import { SectionSkeleton, SettingsSkeleton } from "@/app/settings/_settings/settings-header";

// The members while they load: the header's two lines, then the list's rows.
export default function Loading() {
  return (
    <SettingsSkeleton lines={2}>
      <SectionSkeleton rows={3} />
    </SettingsSkeleton>
  );
}
