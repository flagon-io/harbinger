"use client";

import { EyeOffIcon } from "lucide-react";
import { useState } from "react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

// Controlled, with a label of its own: the label stays the same while the state changes (aria-pressed says which).
export default function ToggleWithText() {
  const [archived, setArchived] = useState(false);
  return (
    <div className="flex flex-col items-center gap-3">
      <Toggle variant="outline" pressed={archived} onPressedChange={setArchived}>
        <EyeOffIcon data-icon="inline-start" />
        Show archived
      </Toggle>
      <p className="text-muted-foreground">{archived ? "Showing archived records" : "Hiding archived records"}</p>
    </div>
  );
}
