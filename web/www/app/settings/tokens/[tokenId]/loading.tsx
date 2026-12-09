import { FactsSkeleton, SettingsSkeleton } from "../../_settings/settings-header";

// A token while it loads: its name, the Token section's heading with its button and its four facts, then its scopes.
export default function Loading() {
  return (
    <SettingsSkeleton lines={0}>
      <FactsSkeleton facts={4} />
      <FactsSkeleton facts={2} action={false} />
    </SettingsSkeleton>
  );
}
