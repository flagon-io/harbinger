"use client";

import { Button } from "@harbinger/ui/components/ui/button";
import { toast } from "@harbinger/ui/components/ui/toast";

// A toast that follows a promise: loading while it runs, then what came of it.
export default function ToastLoading() {
  return (
    <Button
      variant="outline"
      onClick={() =>
        toast.promise(new Promise((done) => setTimeout(done, 1500)), {
          loading: { title: "Archiving 12 records…", type: "loading" },
          success: { title: "12 records archived", type: "success" },
          error: { title: "The records couldn't be archived", type: "error" },
        })
      }
    >
      Loading
    </Button>
  );
}
