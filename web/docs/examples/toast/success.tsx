"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ToastSuccess() {
  return (
    <Button variant="outline" onClick={() => toast.add({ title: "Invitation sent", type: "success" })}>
      Success
    </Button>
  );
}
