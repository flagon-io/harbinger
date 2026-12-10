"use client";

import { DownloadIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { exportFileName } from "@/lib/account-deletion";

import { useStepUp } from "../_settings/step-up";
import { exportAccount } from "./actions";

// Exporting: made as it's asked for, confirming it's you first when the API asks, then saved by the browser as a
// file. Nothing of it is kept anywhere else.
export function ExportAccount() {
  const withStepUp = useStepUp();
  const [pending, setPending] = useState(false);

  async function run() {
    setPending(true);
    const res = await withStepUp(() => exportAccount());
    setPending(false);
    if (!res.ok) {
      toast.add({ title: "Your data wasn't exported", description: res.message, type: "error" });
      return;
    }
    const url = URL.createObjectURL(new Blob([res.json], { type: "application/json" }));
    const link = document.createElement("a");
    link.href = url;
    link.download = exportFileName(new Date());
    link.click();
    URL.revokeObjectURL(url);
    toast.add({ title: "Your data is exported", type: "success" });
  }

  return (
    <Button variant="outline" size="sm" disabled={pending} onClick={run}>
      {pending ? <Spinner aria-hidden /> : <DownloadIcon aria-hidden />}
      Export
    </Button>
  );
}
