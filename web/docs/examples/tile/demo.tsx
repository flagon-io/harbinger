import { Tile } from "@harbinger/ui/components/tile";

export default function TileDemo() {
  return (
    <div className="flex items-end gap-4">
      <Tile size="sm">N</Tile>
      <Tile>N</Tile>
      <Tile size="lg">N</Tile>
      <Tile tone="tint">B</Tile>
    </div>
  );
}
