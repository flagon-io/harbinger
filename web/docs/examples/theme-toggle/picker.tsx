"use client";

import { useThemeChoice } from "@harbinger/ui/components/theme-toggle";
import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

// A picker of its own, from useThemeChoice: nothing is marked until the page has hydrated, since only the browser
// knows the choice.
export default function ThemeTogglePicker() {
  const { theme, setTheme } = useThemeChoice();
  return (
    <ToggleGroup
      variant="outline"
      spacing={0}
      aria-label="Theme"
      value={theme ? [theme] : []}
      onValueChange={(value) => value[0] && setTheme(value[0])}
    >
      <ToggleGroupItem value="system">Auto</ToggleGroupItem>
      <ToggleGroupItem value="light">Light</ToggleGroupItem>
      <ToggleGroupItem value="dark">Dark</ToggleGroupItem>
    </ToggleGroup>
  );
}
