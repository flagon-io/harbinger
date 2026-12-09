"use client";

import { DirectionProvider, useDirection } from "@harbinger/ui/components/ui/direction";

function Reading() {
  const direction = useDirection();
  return <p className="text-muted-foreground">This reads {direction === "rtl" ? "right to left" : "left to right"}.</p>;
}

// useDirection reads the nearest provider's direction, for a component of ours that has to know.
export default function DirectionUseDirection() {
  return (
    <div className="flex flex-col gap-2">
      <Reading />
      <DirectionProvider direction="rtl">
        <div dir="rtl">
          <Reading />
        </div>
      </DirectionProvider>
    </div>
  );
}
