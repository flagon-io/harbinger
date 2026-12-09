"use client";

import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@harbinger/ui/components/ui/resizable";

// A list beside the record it opens, the split dragged to taste.
export default function ResizableDemo() {
  return (
    <ResizablePanelGroup orientation="horizontal" className="min-h-56 rounded-lg border">
      <ResizablePanel defaultSize="35%" minSize="20%">
        <div className="flex h-full flex-col gap-1 p-3">
          <span className="font-medium">Records</span>
          <span className="text-muted-foreground">Acme Supply</span>
          <span className="text-muted-foreground">Juniper Labs</span>
        </div>
      </ResizablePanel>
      <ResizableHandle withHandle />
      <ResizablePanel minSize="30%">
        <div className="flex h-full items-center justify-center p-6 text-muted-foreground">
          Acme Supply&apos;s details
        </div>
      </ResizablePanel>
    </ResizablePanelGroup>
  );
}
