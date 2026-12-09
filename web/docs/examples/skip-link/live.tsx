import { SkipLink } from "@harbinger/ui/components/skip-link";

// The real one. Click into this box's text, then press Tab: the link appears at the window's top corner, as it does
// on every page.
export default function SkipLinkLive() {
  return (
    <div className="flex flex-col items-center gap-2 text-muted-foreground">
      <p tabIndex={-1} className="outline-none">
        Click here, then press Tab.
      </p>
      <SkipLink />
    </div>
  );
}
