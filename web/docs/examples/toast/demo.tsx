"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ToastDemo() {
  return (
    <Button
      variant="outline"
      onClick={() =>
        toast.add({ title: "Changes saved", description: "Acme Supply's settings are up to date.", type: "success" })
      }
    >
      Save settings
    </Button>
  );
}
