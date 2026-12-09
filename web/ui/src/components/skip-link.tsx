// The first thing on every page: a link past the header to the page's own content, for someone moving by keyboard.
// Hidden until it has focus, then shown at the top corner. The page's content carries the id it points at, `content`.
export function SkipLink() {
  return (
    <a
      href="#content"
      className="bg-background text-foreground ring-ring/50 sr-only rounded-md px-4 py-2 text-sm font-medium shadow-md ring-3 focus:not-sr-only focus:fixed focus:inset-s-4 focus:top-4 focus:z-50"
    >
      Skip to content
    </a>
  );
}
