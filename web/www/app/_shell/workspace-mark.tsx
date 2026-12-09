import { Tile } from "@harbinger/ui/components/tile";

// A workspace's mark: its name's first letter on the brand's color, until workspaces have logos. Wherever a workspace
// is named beside others: its sidebar's switcher, your settings' list of them. A Tile, so it keeps its colors in a
// highlighted menu row.
export function WorkspaceMark({ name, small = false }: { name: string; small?: boolean }) {
  return (
    <Tile aria-hidden size={small ? "sm" : "default"}>
      {Array.from(name.trim())[0]?.toUpperCase() ?? "?"}
    </Tile>
  );
}
