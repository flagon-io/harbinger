import { SearchStandIn as StandIn } from "@harbinger/ui/components/search-dialog";

// The docs' words for the search dialog's frame (@harbinger/ui's search-dialog), shared by the panel (search-panel.tsx,
// loaded the first time the dialog opens) and the stand-in shown while it loads, so the two line up and nothing moves
// when one replaces the other. Small, and free of what the panel brings (the result shaping, the recents), since every
// page ships it.

export const placeholder = "Search the docs…";
export const label = "Search the docs";

/**
 * What the dialog shows while its panel loads, the first time it opens: a search box that takes what's typed (the
 * panel picks it up), and the results' skeleton.
 */
export function SearchStandIn({
  search,
  onSearchChange,
  onClose,
}: {
  search: string;
  onSearchChange: (search: string) => void;
  onClose: () => void;
}) {
  return (
    <StandIn value={search} onValueChange={onSearchChange} placeholder={placeholder} label={label} onClose={onClose} />
  );
}
