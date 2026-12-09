"use client";

import { ChevronsUpDownIcon } from "lucide-react";
import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@harbinger/ui/components/ui/collapsible";

// More of a list, shown on request: the first rows always, the rest behind the trigger.
export default function CollapsibleDemo() {
  const [open, setOpen] = useState(false);
  return (
    <Collapsible open={open} onOpenChange={setOpen} className="flex w-full max-w-sm flex-col gap-2">
      <div className="flex items-center justify-between gap-4">
        <h2 className="font-medium">Recent activity</h2>
        <CollapsibleTrigger render={<Button variant="ghost" size="icon-sm" />} aria-label="Show all activity">
          <ChevronsUpDownIcon />
        </CollapsibleTrigger>
      </div>
      <div className="rounded-md border px-3 py-2">Sam Rivera created a record</div>
      <CollapsibleContent className="flex flex-col gap-2">
        <div className="rounded-md border px-3 py-2">Alex Kim joined Acme Supply</div>
        <div className="rounded-md border px-3 py-2">Sam Rivera renamed the workspace</div>
      </CollapsibleContent>
    </Collapsible>
  );
}
