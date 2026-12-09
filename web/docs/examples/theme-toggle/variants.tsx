import { ThemeToggle } from "@harbinger/ui/components/theme-toggle";

// Button's variants and icon sizes, to match what's beside it.
export default function ThemeToggleVariants() {
  return (
    <div className="flex items-center gap-2">
      <ThemeToggle />
      <ThemeToggle variant="outline" />
      <ThemeToggle variant="outline" size="icon-sm" />
    </div>
  );
}
