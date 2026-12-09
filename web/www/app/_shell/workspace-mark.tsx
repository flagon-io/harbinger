import { cn } from "@harbinger/ui/lib/utils";

// A workspace's mark: its name's first letter on the brand's color, until workspaces have logos. Wherever a workspace
// is named beside others: its sidebar's switcher, your settings' list of them.
export function WorkspaceMark({ name, small = false }: { name: string; small?: boolean }) {
  return (
    <span
      aria-hidden
      className={cn(
        "flex shrink-0 items-center justify-center bg-brand type-heading text-brand-foreground",
        small ? "size-5 rounded-sm text-xs" : "size-8 rounded-lg text-base",
      )}
    >
      {Array.from(name.trim())[0]?.toUpperCase() ?? "?"}
    </span>
  );
}
