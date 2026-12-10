"use client";

import { usePathname, useSearchParams } from "next/navigation";
import { useEffect, useRef } from "react";

import { NavigationProgress as Progress, navigationEvent, navigationKind } from "@harbinger/ui/lib/navigation-progress";

/** A URL without its fragment: a part of the same page is the same page. */
const page = (url: string) => url.split("#")[0];

/**
 * The thin bar along the window's top while a page changes, in the mark's color. Next.js says when a navigation starts
 * (lib/navigation-progress, through each app's instrumentation-client.ts); the bar shows if it's still running after a
 * moment, trickles toward the end, and fills and fades once the new page's address commits. With a `loading.tsx`, that's
 * as its skeleton shows: the skeleton says the rest is coming.
 *
 * Every root layout renders it once. It's decoration, hidden from assistive technology, with nothing to focus: the
 * route announcer says when the page has changed. It's outside any Suspense boundary, so it hydrates with the page's
 * shell, before any link can start a navigation: inside one, it could wait to hydrate until the very navigation it's
 * for had finished.
 */
export function NavigationProgress() {
  const ref = useRef<HTMLDivElement>(null);
  const progress = useRef<Progress>(null);
  // The address the router last committed, which a navigation is measured from.
  const committed = useRef("");
  const pathname = usePathname();
  const search = useSearchParams().toString();

  useEffect(() => {
    const bar = new Progress(ref.current!);
    progress.current = bar;
    committed.current = location.href;
    const onNavigation = (event: Event) => {
      const kind = navigationKind(committed.current, (event as CustomEvent<string>).detail);
      if (kind === "start") bar.start();
      else if (kind === "settle") bar.settle();
    };
    // A navigation that lands back on this page, as a redirect can, changes no address: the router replacing the
    // browser's entry with this page's is all that says it's over.
    const onEntry = () => {
      if (page(location.href) === page(committed.current)) bar.settle();
    };
    // Back to this page from the browser's cache, as it was when it was left: perhaps loading another site.
    const onShow = (event: PageTransitionEvent) => event.persisted && bar.reset();
    const history = "navigation" in window ? (window.navigation as EventTarget) : null;
    window.addEventListener(navigationEvent, onNavigation);
    window.addEventListener("pageshow", onShow);
    history?.addEventListener("currententrychange", onEntry);
    return () => {
      window.removeEventListener(navigationEvent, onNavigation);
      window.removeEventListener("pageshow", onShow);
      history?.removeEventListener("currententrychange", onEntry);
      bar.reset();
      progress.current = null;
    };
  }, []);

  // A new address has committed (the router has written it to the address bar already): the navigation is over,
  // whatever is still streaming in behind its skeletons.
  useEffect(() => {
    committed.current = location.href;
    progress.current?.settle();
  }, [pathname, search]);

  // Above everything, dialogs and sheets included (z-50), fixed so it moves nothing. The strip fades; the bar inside
  // it grows: easing out over 12 seconds to nine tenths, so it creeps ever slower and never arrives, then to the end in
  // a fifth of a second once the page has.
  return (
    <div
      ref={ref}
      aria-hidden="true"
      data-slot="navigation-progress"
      data-state="idle"
      className="group pointer-events-none fixed inset-x-0 top-0 z-100 h-0.75 opacity-0 transition-opacity duration-150 data-[state=done]:opacity-100 data-[state=fading]:duration-300 data-[state=loading]:opacity-100 motion-reduce:transition-none"
    >
      <div className="bg-mark h-full origin-left scale-x-0 transition-transform duration-0 ease-out group-data-[state=done]:scale-x-100 group-data-[state=done]:duration-200 group-data-[state=fading]:scale-x-100 group-data-[state=loading]:scale-x-90 group-data-[state=loading]:duration-12000 motion-reduce:transition-none rtl:origin-right" />
    </div>
  );
}
