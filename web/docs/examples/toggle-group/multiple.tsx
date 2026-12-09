"use client";

import { useState } from "react";

import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

// Several at once: which columns a table shows. `multiple` lets more than one be pressed.
export default function ToggleGroupMultiple() {
  const [columns, setColumns] = useState(["name", "owner"]);
  return (
    <div className="flex flex-col items-center gap-3">
      <ToggleGroup multiple value={columns} onValueChange={setColumns} variant="outline" aria-label="Columns">
        <ToggleGroupItem value="name">Name</ToggleGroupItem>
        <ToggleGroupItem value="owner">Owner</ToggleGroupItem>
        <ToggleGroupItem value="status">Status</ToggleGroupItem>
        <ToggleGroupItem value="updated">Updated</ToggleGroupItem>
      </ToggleGroup>
      <p className="text-muted-foreground">Showing: {columns.join(", ") || "nothing"}</p>
    </div>
  );
}
