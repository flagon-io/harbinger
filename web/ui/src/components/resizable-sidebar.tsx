"use client";

import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
} from "react";

import { cn } from "@harbinger/ui/lib/utils";
import {
  cookieValue,
  DOUBLE_CLICK_MS,
  dragResult,
  keyResult,
  ResizeGesture,
  SIDEBAR_WIDTH_DEFAULT,
  SIDEBAR_WIDTH_MAX,
  SIDEBAR_STATE_COOKIE,
  SIDEBAR_WIDTH_COOKIE,
  SIDEBAR_WIDTH_MIN,
  parseSidebarWidth,
  sidebarWidthCookie,
} from "@harbinger/ui/lib/sidebar-width";
import { SidebarProvider, useSidebar } from "@harbinger/ui/components/ui/sidebar";

type SidebarWidthContext = {
  /** The width someone chose, in pixels; undefined for the default. */
  width: number | undefined;
  /** Sets the width (undefined: back to the default), and keeps it in the cookie unless `persist` is false. */
  setWidth: (width: number | undefined, persist?: boolean) => void;
  /** Whether it's being dragged: the provider turns its transitions off meanwhile. */
  setResizing: (resizing: boolean) => void;
};

const WidthContext = createContext<SidebarWidthContext | null>(null);

/**
 * shadcn's SidebarProvider, resizable: the width someone dragged the sidebar to, set as its `--sidebar-width`, and kept
 * in a cookie (lib/sidebar-width). The server reads the cookie (parseSidebarWidth) and passes it as `defaultWidth`, so
 * the sidebar is drawn at its width from the first frame. Put a SidebarResizeHandle in the sidebar, where shadcn's
 * SidebarRail would go.
 *
 * Open or collapsed, and the width, are read again from their cookies each time the provider is shown, before it's
 * painted. Each of the app's layouts has a provider of its own, and the router may show one with what the server said
 * before the sidebar changed in another (a page prefetched, or kept from before): collapse the workspace's sidebar,
 * go to its settings, and theirs was open. The first render still takes the server's values, which the cookies gave,
 * so hydration matches.
 *
 * Put right that way, the sidebar changes at once, never easing. A layout shown again is shown as it was, and the
 * commit that shows it reads the page's layout before the cookies' state is drawn (React keeping focus on the link
 * you followed, the router scrolling), so the browser has already styled the stale sidebar and would ease from it:
 * collapsing, or opening, as you arrive. While it's put right, `data-settling` turns the sidebar's transitions off
 * (globals.css), its new styles are applied, and they come back with nothing left to ease.
 */
export function ResizableSidebarProvider({
  defaultWidth,
  defaultOpen = true,
  open: openProp,
  onOpenChange,
  style,
  ...props
}: Omit<ComponentProps<typeof SidebarProvider>, "ref"> & {
  /** The width it starts at, in pixels, from the cookie; undefined for shadcn's 16rem. */
  defaultWidth?: number;
}) {
  const [width, setWidthState] = useState(defaultWidth);
  const [openState, setOpenState] = useState(defaultOpen);
  const open = openProp ?? openState;
  const setOpen = useCallback(
    (next: boolean) => {
      setOpenState(next);
      onOpenChange?.(next);
    },
    [onOpenChange],
  );
  // What's drawn. A layout shown again isn't rendered again, so the effect below compares the cookies with this.
  const drawn = useRef({ open, width });
  useLayoutEffect(() => {
    drawn.current = { open, width };
  }, [open, width]);
  const wrapper = useRef<HTMLDivElement>(null);
  const [settling, setSettling] = useState(false);
  // What the cookies say now, whatever the server said when this layout was drawn.
  useLayoutEffect(() => {
    const state = cookieValue(document.cookie, SIDEBAR_STATE_COOKIE);
    const nextOpen = state === undefined ? drawn.current.open : state !== "false";
    const nextWidth = parseSidebarWidth(cookieValue(document.cookie, SIDEBAR_WIDTH_COOKIE));
    if (nextOpen === drawn.current.open && nextWidth === drawn.current.width) {
      return;
    }
    setSettling(true);
    setOpenState(nextOpen);
    setWidthState(nextWidth);
  }, []);
  // Put right with the transitions off: reading the layout applies the new styles now, before they're back on.
  useLayoutEffect(() => {
    if (!settling) {
      return;
    }
    wrapper.current?.getBoundingClientRect();
    setSettling(false);
  }, [settling]);
  const [resizing, setResizing] = useState(false);
  const setWidth = useCallback((next: number | undefined, persist = true) => {
    setWidthState(next);
    if (persist) {
      document.cookie = sidebarWidthCookie(next);
    }
  }, []);
  const context = useMemo(() => ({ width, setWidth, setResizing }), [width, setWidth]);
  return (
    <WidthContext.Provider value={context}>
      <SidebarProvider
        open={open}
        onOpenChange={setOpen}
        ref={wrapper}
        data-resizing={resizing || undefined}
        data-settling={settling || undefined}
        // Only a chosen width: shadcn's provider puts its own first, and an undefined one here would unset it.
        style={(width === undefined ? style : { "--sidebar-width": `${width}px`, ...style }) as CSSProperties}
        {...props}
      />
    </WidthContext.Provider>
  );
}

/**
 * The sidebar's edge, to drag: a strip the width of the gap beside it, showing a line in the brand's color on hover,
 * on focus and while it's dragged. Dragging sets the width, between 13rem and 26rem; dragging it narrower than 9rem
 * collapses the sidebar to its icons. A click (no movement) collapses or opens it, as shadcn's rail does; a
 * double-click puts the width back to the default. By keyboard it's a separator: the arrows move it, Home and End go to
 * the narrowest and widest, Enter collapses or opens it. A desktop's only: on a phone the sidebar is a sheet.
 */
export function SidebarResizeHandle({ className, ...props }: ComponentProps<"div">) {
  const context = useContext(WidthContext);
  if (!context) {
    throw new Error("SidebarResizeHandle must be used within a ResizableSidebarProvider.");
  }
  const { width: chosen, setWidth, setResizing } = context;
  const { open, setOpen, toggleSidebar, isMobile } = useSidebar();
  const width = chosen ?? SIDEBAR_WIDTH_DEFAULT;

  const gesture = useRef(new ResizeGesture());
  const drag = useRef<{ offset: number; side: "left" | "right"; container: Element }>(null);
  const pendingClick = useRef<ReturnType<typeof setTimeout>>(undefined);
  const [dragging, setDragging] = useState(false);

  // While dragging, the cursor holds and nothing is selected, wherever the pointer goes (globals.css).
  useEffect(() => {
    if (!dragging) {
      return;
    }
    document.documentElement.setAttribute("data-sidebar-resizing", "");
    setResizing(true);
    return () => {
      document.documentElement.removeAttribute("data-sidebar-resizing");
      setResizing(false);
    };
  }, [dragging, setResizing]);

  useEffect(() => () => clearTimeout(pendingClick.current), []);

  if (isMobile) {
    return null;
  }

  const onPointerDown = (event: PointerEvent<HTMLDivElement>) => {
    // A phone's sidebar is a sheet, and the main button is the only one that drags.
    if (event.pointerType === "touch" || event.button !== 0) {
      return;
    }
    const container = event.currentTarget.closest("[data-slot=sidebar-container]");
    if (!container) {
      return;
    }
    event.preventDefault();
    event.currentTarget.setPointerCapture(event.pointerId);
    const side = container.getAttribute("data-side") === "right" ? "right" : "left";
    const rect = container.getBoundingClientRect();
    // Where on the handle it was pressed, so the edge stays under the pointer rather than jumping to it.
    const offset = side === "left" ? rect.right - event.clientX : event.clientX - rect.left;
    drag.current = { offset, side, container };
    gesture.current.down(event.clientX);
  };

  const onPointerMove = (event: PointerEvent<HTMLDivElement>) => {
    const d = drag.current;
    if (!d || !gesture.current.move(event.clientX)) {
      return;
    }
    if (!dragging) {
      clearTimeout(pendingClick.current);
      setDragging(true);
    }
    const rect = d.container.getBoundingClientRect();
    const target = d.side === "left" ? event.clientX + d.offset - rect.left : rect.right - event.clientX + d.offset;
    const result = dragResult(target);
    if (result.collapsed) {
      if (open) {
        setOpen(false);
      }
      return;
    }
    if (!open) {
      setOpen(true);
    }
    // Kept once it's let go, not on every move.
    setWidth(result.width, false);
  };

  const end = (event: PointerEvent<HTMLDivElement>, cancelled: boolean) => {
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    const d = drag.current;
    drag.current = null;
    setDragging(false);
    if (!d) {
      return;
    }
    if (cancelled) {
      gesture.current.cancel();
      return;
    }
    switch (gesture.current.up(event.timeStamp)) {
      case "drag":
        if (chosen !== undefined) {
          setWidth(chosen);
        }
        break;
      case "click":
        // Waits, in case it's the first of a double-click.
        pendingClick.current = setTimeout(toggleSidebar, DOUBLE_CLICK_MS);
        break;
      case "double-click":
        clearTimeout(pendingClick.current);
        setWidth(undefined);
        setOpen(true);
        break;
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const side = event.currentTarget.closest("[data-side=right]") ? "right" : "left";
    const result = keyResult(event.key, { width, open, shift: event.shiftKey, side });
    if (!result) {
      return;
    }
    event.preventDefault();
    if (result.action === "toggle") {
      toggleSidebar();
      return;
    }
    if (!open) {
      setOpen(true);
    }
    setWidth(result.width);
  };

  return (
    // A focusable separator with a value is a widget, as WAI-ARIA says (the window splitter pattern), which the lint
    // reads as a static one.
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- a focusable separator is a widget
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize sidebar"
      aria-valuenow={width}
      aria-valuemin={SIDEBAR_WIDTH_MIN}
      aria-valuemax={SIDEBAR_WIDTH_MAX}
      aria-valuetext={open ? `${width} pixels wide` : "Collapsed"}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a focusable separator is a widget
      tabIndex={0}
      title="Drag to resize, click to collapse"
      data-slot="sidebar-resize-handle"
      data-dragging={dragging || undefined}
      onPointerDown={onPointerDown}
      onPointerMove={onPointerMove}
      onPointerUp={(event) => end(event, false)}
      onPointerCancel={(event) => end(event, true)}
      onKeyDown={onKeyDown}
      className={cn(
        "group/resize absolute inset-y-0 z-20 hidden w-2 cursor-col-resize touch-none outline-none select-none md:block",
        "in-data-[side=left]:right-0 in-data-[side=right]:left-0",
        "focus-visible:ring-ring focus-visible:rounded-sm focus-visible:ring-2",
        className,
      )}
      {...props}
    >
      <div
        aria-hidden
        className="group-hover/resize:bg-brand group-focus-visible/resize:bg-brand group-data-dragging/resize:bg-brand pointer-events-none absolute inset-y-3 left-1/2 w-px -translate-x-1/2 bg-transparent transition-colors duration-150"
      />
    </div>
  );
}
