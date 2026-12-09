"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

// What can be undone is done at once, and the toast offers the undo.
export default function ToastWithAction() {
  return (
    <Button
      variant="outline"
      onClick={() => {
        const id = toast.add({
          title: "Record archived",
          description: "“Acme Supply” moved to the archive.",
          type: "success",
          actionProps: {
            children: "Undo",
            onClick: () => {
              toast.close(id);
              toast.add({ title: "“Acme Supply” restored" });
            },
          },
        });
      }}
    >
      With an action
    </Button>
  );
}
