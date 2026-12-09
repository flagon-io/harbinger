"use client";

import { MonitorIcon, MoonIcon, SunIcon } from "lucide-react";
import { useTheme } from "next-themes";
import { type ComponentProps, useSyncExternalStore } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

export const themes = [
  { value: "light", label: "Light", Icon: SunIcon },
  { value: "dark", label: "Dark", Icon: MoonIcon },
  { value: "system", label: "Auto", Icon: MonitorIcon },
] as const;

// Whether this is the browser after hydration: only it knows the stored choice, so the server and the first render
// show auto's icon, rather than a choice that may be wrong.
const noop = () => () => {};
function useHydrated() {
  return useSyncExternalStore(
    noop,
    () => true,
    () => false,
  );
}

// The theme chosen, as far as this render can know it, and the way to choose another.
function useChosenTheme() {
  const { theme, setTheme } = useTheme();
  const hydrated = useHydrated();
  const current = themes.find((t) => t.value === (hydrated ? theme : "system")) ?? themes[2];
  return { current, setTheme };
}

/**
 * The theme chosen, null until hydrated (only the browser knows it), and the way to choose another: for a picker of
 * its own (settings' Appearance), which marks nothing rather than a choice that may be wrong.
 */
export function useThemeChoice(): { theme: string | null; setTheme: (theme: string) => void } {
  const { theme, setTheme } = useTheme();
  const hydrated = useHydrated();
  return { theme: hydrated ? (theme ?? "system") : null, setTheme };
}

// Light, dark or auto (the system's), auto the default: a button showing the current one, opening a menu of the
// three. size and variant are the button's (one of shadcn's icon sizes, and its variants), to match what's beside it.
export function ThemeToggle({
  className,
  size = "icon",
  variant = "ghost",
}: {
  className?: string;
  size?: ComponentProps<typeof Button>["size"];
  variant?: ComponentProps<typeof Button>["variant"];
}) {
  const { current, setTheme } = useChosenTheme();
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={<Button variant={variant} size={size} className={className} aria-label={`Theme: ${current.label}`} />}
      >
        <current.Icon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-36">
        <DropdownMenuRadioGroup value={current.value} onValueChange={(value: string) => setTheme(value)}>
          {themes.map(({ value, label, Icon }) => (
            <DropdownMenuRadioItem key={value} value={value}>
              <Icon /> {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// The same three as a submenu, in a menu that's already open (an account menu): the current one's icon on its item.
export function ThemeSubmenu() {
  const { current, setTheme } = useChosenTheme();
  return (
    <DropdownMenuSub>
      <DropdownMenuSubTrigger>
        <current.Icon />
        Theme
      </DropdownMenuSubTrigger>
      <DropdownMenuSubContent className="w-36">
        <DropdownMenuRadioGroup value={current.value} onValueChange={(value: string) => setTheme(value)}>
          {themes.map(({ value, label, Icon }) => (
            <DropdownMenuRadioItem key={value} value={value}>
              <Icon /> {label}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuSubContent>
    </DropdownMenuSub>
  );
}
