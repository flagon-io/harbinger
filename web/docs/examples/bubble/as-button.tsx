"use client";

import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";

// A suggestion to press: the content renders as a button, and keeps the bubble's look.
export default function BubbleAsButton() {
  return (
    <div className="flex flex-col gap-2">
      {["Summarize this record", "Who owns it?"].map((prompt) => (
        <Bubble key={prompt} variant="outline">
          <BubbleContent render={<button type="button" onClick={() => undefined} />}>{prompt}</BubbleContent>
        </Bubble>
      ))}
    </div>
  );
}
