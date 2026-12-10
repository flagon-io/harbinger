"use client";

import { useEffect } from "react";

/**
 * "/" focuses the marketplace's search, from anywhere on the page but a field, where it's typed as itself. It draws
 * nothing: the search shows the key beside it.
 */
export function SearchShortcut({ target }: { target: string }) {
  useEffect(() => {
    function onKey(event: KeyboardEvent) {
      if (event.key !== "/" || event.ctrlKey || event.metaKey || event.altKey || event.defaultPrevented) {
        return;
      }
      const at = event.target;
      if (
        at instanceof HTMLElement &&
        (at.isContentEditable || at.closest("input, textarea, select, [role='textbox']") !== null)
      ) {
        return;
      }
      const input = document.getElementById(target);
      if (input instanceof HTMLInputElement) {
        event.preventDefault();
        input.focus();
        input.select();
      }
    }
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [target]);
  return null;
}
