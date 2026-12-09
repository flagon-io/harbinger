import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

// spacing={0} joins the items into one control.
export default function ToggleGroupJoined() {
  return (
    <ToggleGroup defaultValue={["open"]} variant="outline" spacing={0} aria-label="Status">
      <ToggleGroupItem value="open">Open</ToggleGroupItem>
      <ToggleGroupItem value="done">Done</ToggleGroupItem>
      <ToggleGroupItem value="all">All</ToggleGroupItem>
    </ToggleGroup>
  );
}
