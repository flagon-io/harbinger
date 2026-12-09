"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

// For a background action that failed after the person moved on. A form's own error stays on the form.
export default function ToastError() {
  return (
    <Button
      variant="outline"
      onClick={() =>
        toast.add({
          title: "The export failed",
          description: "Nothing was sent. Try again from Exports.",
          type: "error",
        })
      }
    >
      Error
    </Button>
  );
}
