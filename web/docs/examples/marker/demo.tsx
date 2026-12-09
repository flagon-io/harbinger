import { Marker, MarkerContent } from "@harbinger/ui/components/ui/marker";

// Where a thread's day changes.
export default function MarkerDemo() {
  return (
    <Marker variant="separator" className="max-w-md">
      <MarkerContent>Today</MarkerContent>
    </Marker>
  );
}
