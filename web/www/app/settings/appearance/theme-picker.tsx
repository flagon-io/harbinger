"use client";

import { MonitorIcon, MoonIcon, SunIcon } from "lucide-react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { useThemeChoice } from "@harbinger/ui/components/theme-toggle";
import { FieldLabel } from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";

// The same three as the theme menu, with the same names: auto, the default, follows the device.
const themes = [
  { value: "system", label: "Auto", description: "Follows your device", Icon: MonitorIcon },
  { value: "light", label: "Light", description: "Always light", Icon: SunIcon },
  { value: "dark", label: "Dark", description: "Always dark", Icon: MoonIcon },
] as const;

type Theme = (typeof themes)[number]["value"];

// The theme as three cards, each a small drawing of a page in it, chosen as a radio group (arrow keys move between
// them). The site's own theme (next-themes, and its cookie shared by www, the docs and every workspace), so a choice
// here is the theme menu's too, and applies at once. Only the browser knows it, so nothing is marked until the page
// has hydrated, and the cards are the same size either way.
export function ThemePicker() {
  const { theme, setTheme } = useThemeChoice();
  return (
    <SettingsSection
      id="theme"
      title="Theme"
      description="Applies at once, wherever you use Harbinger in this browser."
    >
      <RadioGroup
        aria-labelledby="theme"
        value={theme}
        onValueChange={(value) => setTheme(String(value))}
        className="grid gap-4 sm:grid-cols-3"
      >
        {themes.map(({ value, label, description, Icon }) => (
          <FieldLabel
            key={value}
            htmlFor={`theme-${value}`}
            className="w-full cursor-pointer flex-col items-stretch gap-0 overflow-hidden rounded-lg border p-0 font-normal has-focus-visible:ring-3 has-focus-visible:ring-ring/50 has-data-checked:border-brand has-data-checked:bg-transparent has-data-checked:ring-2 has-data-checked:ring-brand/30 dark:has-data-checked:bg-transparent"
          >
            <Preview value={value} />
            <span className="flex items-center gap-3 border-t p-3">
              <RadioGroupItem id={`theme-${value}`} value={value} />
              <Icon aria-hidden className="size-4 text-muted-foreground" />
              <span className="flex flex-col">
                <span className="text-sm font-medium">{label}</span>
                <span className="text-xs text-muted-foreground">{description}</span>
              </span>
            </span>
          </FieldLabel>
        ))}
      </RadioGroup>
    </SettingsSection>
  );
}

// A page in the theme, in fixed colors whatever the theme now: half light and half dark for auto.
function Preview({ value }: { value: Theme }) {
  const page = (dark: boolean) => (
    <span className={`flex h-full flex-1 flex-col gap-1.5 p-3 ${dark ? "bg-neutral-900" : "bg-neutral-100"}`}>
      <span className={`block h-2 w-1/2 rounded-sm ${dark ? "bg-neutral-600" : "bg-neutral-300"}`} />
      <span className={`block h-2 w-3/4 rounded-sm ${dark ? "bg-neutral-700" : "bg-neutral-200"}`} />
      <span className={`mt-auto block h-4 w-1/3 rounded-sm ${dark ? "bg-neutral-200" : "bg-neutral-800"}`} />
    </span>
  );
  return (
    <span aria-hidden className="flex h-24">
      {value === "system" ? (
        <>
          {page(false)}
          {page(true)}
        </>
      ) : (
        page(value === "dark")
      )}
    </span>
  );
}
