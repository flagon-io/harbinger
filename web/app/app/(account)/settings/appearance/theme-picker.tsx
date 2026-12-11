"use client";

import { MonitorIcon, MoonIcon, SunIcon } from "lucide-react";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { useThemeChoice } from "@harbinger/ui/components/theme-toggle";
import { Field, FieldContent, FieldDescription, FieldLabel, FieldTitle } from "@harbinger/ui/components/ui/field";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { pageColors, palette } from "@harbinger/ui/lib/brand";

// The same three as the theme menu, with the same names: auto, the default, follows the device.
const themes = [
  { value: "system", label: "Auto", description: "Follows your device", Icon: MonitorIcon },
  { value: "light", label: "Light", description: "Always light", Icon: SunIcon },
  { value: "dark", label: "Dark", description: "Always dark", Icon: MoonIcon },
] as const;

type Theme = (typeof themes)[number]["value"];

// The theme as three cards, each a small drawing of a page in it, chosen as a radio group (arrow keys move between
// them). The site's own theme (next-themes, and its cookie shared by www, the app, the docs and every workspace), so a
// choice here is the theme menu's too, and applies at once. Only the browser knows it, so nothing is marked until the
// page has hydrated, and the cards are the same size either way.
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
        className="grid gap-3 sm:grid-cols-3"
      >
        {themes.map(({ value, label, description, Icon }) => (
          <FieldLabel key={value} htmlFor={`theme-${value}`}>
            <Field orientation="horizontal">
              <FieldContent>
                <Preview value={value} />
                <FieldTitle>
                  <Icon aria-hidden className="text-muted-foreground" />
                  {label}
                </FieldTitle>
                <FieldDescription>{description}</FieldDescription>
              </FieldContent>
              <RadioGroupItem id={`theme-${value}`} value={value} />
            </Field>
          </FieldLabel>
        ))}
      </RadioGroup>
    </SettingsSection>
  );
}

// A page in the theme, in its own colors whatever the theme now (a drawing of the other theme can't take the page's
// tokens): its ground, two lines of text in the theme's neutral greys (shadcn's neutral 300 and 700, as the themes'
// own greys are), and its main button in the brand's green. Half light and half dark for auto.

const shades = {
  light: { ground: pageColors.light, line: "#d4d4d4", button: palette.acidDeep },
  dark: { ground: pageColors.dark, line: "#404040", button: palette.acid },
};

function Preview({ value }: { value: Theme }) {
  const page = (dark: boolean) => {
    const { ground, line, button } = shades[dark ? "dark" : "light"];
    return (
      <span className="flex h-full flex-1 flex-col gap-1.5 p-3" style={{ backgroundColor: ground }}>
        <span className="block h-2 w-1/2 rounded-sm" style={{ backgroundColor: line }} />
        <span className="block h-2 w-3/4 rounded-sm opacity-60" style={{ backgroundColor: line }} />
        <span className="mt-auto block h-4 w-1/3 rounded-sm" style={{ backgroundColor: button }} />
      </span>
    );
  };
  return (
    <span aria-hidden className="mb-2 flex h-24 overflow-hidden rounded-md border">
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
