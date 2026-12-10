// The bar mid-way, along the top of a window drawn small. The real one is along the top of this one: follow a link.
export default function NavigationProgressDemo() {
  return (
    <div className="relative h-40 w-full overflow-hidden rounded-lg border bg-background">
      <div aria-hidden="true" className="absolute inset-x-0 top-0 h-0.75 w-3/5 bg-mark" />
      <div className="flex h-12 items-center justify-end gap-4 border-b px-4 text-muted-foreground">
        <span>Records</span>
        <span>Members</span>
        <span>Settings</span>
      </div>
    </div>
  );
}
