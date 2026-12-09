import { SettingsHeader } from "../_settings/settings-header";
import { ThemePicker } from "./theme-picker";

// The page itself, which asks the API nothing: so its loading.tsx is the page, never a skeleton of it.
export function Appearance() {
  return (
    <>
      <SettingsHeader title="Appearance">
        <p>Choose how Harbinger looks on this device. It follows your device&apos;s setting until you pick one.</p>
      </SettingsHeader>
      <ThemePicker />
    </>
  );
}
