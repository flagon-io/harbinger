import { tapHeight } from "@harbinger/ui/lib/tap";

// One look for every sidebar link, the workspace's pages and every settings' alike: the sidebar's own text, thumb-sized
// on a phone's sheet, and the page you're on in the brand's tint.

/** A sidebar link's row. */
export const navRow = tapHeight;

/** The page you're on, among them. */
export const navCurrent = "data-active:bg-brand-tint data-active:text-brand data-active:hover:text-brand";
