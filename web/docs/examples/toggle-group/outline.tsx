import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

export default function ToggleGroupOutline() {
  return (
    <ToggleGroup defaultValue={["week"]} variant="outline" aria-label="Range">
      <ToggleGroupItem value="day">Day</ToggleGroupItem>
      <ToggleGroupItem value="week">Week</ToggleGroupItem>
      <ToggleGroupItem value="month">Month</ToggleGroupItem>
    </ToggleGroup>
  );
}
