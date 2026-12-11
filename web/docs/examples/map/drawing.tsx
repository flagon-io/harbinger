"use client";

import { useState } from "react";

import { MapView, type Position } from "@harbinger/ui/components/map";

// Drawing an area: click the map at each corner, or move it and add a corner at its center, by keyboard; take one
// back, or clear it. The corners are the page's state: the map draws them, and says how many there are beside it.
export default function MapDrawing() {
  const [corners, setCorners] = useState<Position[]>([
    [-75.6, 39.72],
    [-75.52, 39.72],
    [-75.56, 39.78],
  ]);
  return (
    <div className="flex w-full flex-col gap-2">
      <MapView
        label="The area being drawn"
        source={null}
        drawing={{ corners, onChange: setCorners, color: "var(--chart-4)" }}
        className="h-80 w-full"
      />
      <p aria-live="polite" className="text-sm text-muted-foreground">
        {corners.length === 0 ? "No area drawn." : `${corners.length} corners drawn.`}
      </p>
    </div>
  );
}
