import { FactsSkeleton, SettingsSkeleton } from "../../_settings/settings-header";

// A session while it loads: its heading with its button, and its six facts.
export default function Loading() {
  return (
    <SettingsSkeleton lines={0}>
      <FactsSkeleton facts={6} />
    </SettingsSkeleton>
  );
}
