// The skip link as it shows once it has focus. On a page it's hidden (sr-only) until Tab reaches it, first of all.
export default function SkipLinkDemo() {
  return (
    <div className="relative h-40 w-full overflow-hidden rounded-lg border bg-muted/40">
      <a
        href="#content"
        className="absolute inset-s-4 top-4 rounded-md bg-background px-4 py-2 text-sm font-medium text-foreground shadow-md ring-3 ring-ring/50"
      >
        Skip to content
      </a>
      <div className="flex h-12 items-center justify-end gap-4 border-b bg-background px-4 text-muted-foreground">
        <span>Records</span>
        <span>Members</span>
        <span>Settings</span>
      </div>
    </div>
  );
}
