"use client";

import { type MapArea, type MapLine, type MapPoint, MapView } from "@harbinger/ui/components/map";

const area: MapArea = {
  id: "north",
  title: "North",
  color: "var(--chart-1)",
  rings: [
    [
      [-75.62, 39.71],
      [-75.5, 39.71],
      [-75.5, 39.79],
      [-75.62, 39.79],
      [-75.62, 39.71],
    ],
  ],
};

const depot: MapPoint = { id: "depot", position: [-75.55, 39.74], title: "The depot", label: "D", kind: "depot" };

const stops: MapPoint[] = [
  { id: "1", position: [-75.6, 39.76], title: "Stop 1: Acme Supply", label: "1", color: "var(--chart-2)" },
  { id: "2", position: [-75.57, 39.78], title: "Stop 2: Northwind", label: "2", color: "var(--chart-2)" },
  { id: "3", position: [-75.52, 39.75], title: "Stop 3: Fabrikam", label: "3", color: "var(--chart-2)" },
];

const route: MapLine = {
  id: "route",
  title: "Dana's route",
  color: "var(--chart-2)",
  positions: [depot.position, ...stops.map((s) => s.position), depot.position],
};

// A territory, its depot, and a route through three stops and back, in the theme's chart colors. The gallery has no
// tiles of its own, so the map says so and draws the places alone.
export default function MapDemo() {
  return (
    <MapView
      label="A route in the North territory"
      source={null}
      areas={[area]}
      lines={[route]}
      points={[depot, ...stops]}
      className="h-80 w-full"
    />
  );
}
