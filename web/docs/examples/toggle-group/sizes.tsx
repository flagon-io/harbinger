import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

export default function ToggleGroupSizes() {
  return (
    <div className="flex flex-col items-center gap-3">
      {(["sm", "default", "lg"] as const).map((size) => (
        <ToggleGroup key={size} size={size} variant="outline" defaultValue={["a"]} aria-label={`Size ${size}`}>
          <ToggleGroupItem value="a">A</ToggleGroupItem>
          <ToggleGroupItem value="b">B</ToggleGroupItem>
          <ToggleGroupItem value="c">C</ToggleGroupItem>
        </ToggleGroup>
      ))}
    </div>
  );
}
