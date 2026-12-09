"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ToastWarning() {
  return (
    <Button
      variant="outline"
      onClick={() =>
        toast.add({
          title: "Saved, with a gap",
          description: "Two rows had no owner and were skipped.",
          type: "warning",
        })
      }
    >
      Warning
    </Button>
  );
}
