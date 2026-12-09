// Where a scrolling box should scroll to show an item in it: nowhere when the item is already wholly in view, or else
// with the item in the middle, as near as the box's ends allow. Boxes as the browser measures them on screen
// (getBoundingClientRect); scrollTop is the box's own. Setting the box's scrollTop moves only the box, where the
// browser's scrollIntoView would scroll the page too.

type Box = { top: number; bottom: number };

export function revealTop(view: Box & { scrollTop: number; scrollHeight: number }, item: Box): number | null {
  if (item.top >= view.top && item.bottom <= view.bottom) return null;
  const height = view.bottom - view.top;
  const at = item.top - view.top + view.scrollTop;
  const centered = at - (height - (item.bottom - item.top)) / 2;
  return Math.round(Math.min(Math.max(0, centered), Math.max(0, view.scrollHeight - height)));
}

/** Scrolls the Scroll Area holding el, and only it, to show el (revealTop). */
export function revealInScrollArea(el: Element | null): void {
  const view = el?.closest<HTMLElement>('[data-slot="scroll-area-viewport"]');
  if (!el || !view) return;
  const v = view.getBoundingClientRect();
  const top = revealTop(
    { top: v.top, bottom: v.bottom, scrollTop: view.scrollTop, scrollHeight: view.scrollHeight },
    el.getBoundingClientRect(),
  );
  if (top !== null) view.scrollTop = top;
}
