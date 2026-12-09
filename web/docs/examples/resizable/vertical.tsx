"use client";

import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from "@harbinger/ui/components/ui/resizable";

export default function ResizableVertical() {
  return (
    <ResizablePanelGroup orientation="vertical" className="min-h-64 rounded-lg border">
      <ResizablePanel defaultSize="60%">
        <div className="flex h-full items-center justify-center p-6 text-muted-foreground">Editor</div>
      </ResizablePanel>
      <ResizableHandle />
      <ResizablePanel defaultSize="40%">
        <div className="flex h-full items-center justify-center p-6 text-muted-foreground">Preview</div>
      </ResizablePanel>
    </ResizablePanelGroup>
  );
}
