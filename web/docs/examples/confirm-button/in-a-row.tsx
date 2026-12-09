"use client";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { toast } from "@harbinger/ui/components/ui/toast";

const tokens = [
  { id: "t1", name: "Deploy script", used: "Used 2 hours ago" },
  { id: "t2", name: "Nightly export", used: "Never used" },
];

// One per row, every button reading "Revoke": each is named for its row, through the row's own title.
export default function ConfirmButtonInARow() {
  return (
    <ul className="flex w-full max-w-lg flex-col divide-y rounded-lg border">
      {tokens.map((t) => (
        <li key={t.id} className="flex items-center gap-4 px-4 py-3">
          <div className="flex min-w-0 flex-1 flex-col">
            <span id={`${t.id}-name`} className="font-medium">
              {t.name}
            </span>
            <span className="text-muted-foreground">{t.used}</span>
          </div>
          <ConfirmButton
            label="Revoke"
            id={`${t.id}-revoke`}
            ariaLabelledBy={`${t.id}-revoke ${t.id}-name`}
            title={`Revoke “${t.name}”?`}
            description="Anything using this token stops working at once."
            confirm="Revoke token"
            action={async () => undefined}
            onConfirmed={() => toast.add({ title: `“${t.name}” revoked`, type: "success" })}
          />
        </li>
      ))}
    </ul>
  );
}
