"use client";

import { PrinterIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";

/** Opens the browser's print dialog; left off the paper itself. */
export function PrintButton() {
  return (
    <Button type="button" size="sm" onClick={() => window.print()} className="print:hidden">
      <PrinterIcon aria-hidden data-icon="inline-start" />
      Print
    </Button>
  );
}
