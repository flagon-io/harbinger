import { PlusIcon } from "lucide-react";

import { Tile } from "@harbinger/ui/components/tile";

// Making a new workspace, under a list of them: a small mark's outline, dashed, with a plus, so its words line up with
// the workspaces' names above it.
export function NewWorkspaceMark() {
  return (
    <span
      aria-hidden
      className="flex size-6 shrink-0 items-center justify-center rounded-md border border-dashed border-current/40"
    >
      <PlusIcon className="size-3.5" />
    </span>
  );
}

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
