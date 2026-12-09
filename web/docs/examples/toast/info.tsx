"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ToastInfo() {
  return (
    <Button
      variant="outline"
      onClick={() =>
        toast.add({ title: "Export started", description: "We'll email you when it's ready.", type: "info" })
      }
    >
      Info
    </Button>
  );
}
