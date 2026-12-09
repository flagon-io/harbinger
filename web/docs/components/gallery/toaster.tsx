"use client";

import dynamic from "next/dynamic";

// Where the design system's live examples raise their toasts, as the product's layout has one. Loaded after the page,
// in the browser alone: nothing toasts before an example is pressed.
export const GalleryToaster = dynamic(() => import("@harbinger/ui/components/ui/toast").then((m) => m.Toaster), {
  ssr: false,
});
