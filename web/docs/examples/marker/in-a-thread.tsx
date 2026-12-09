import { PencilIcon } from "lucide-react";

import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Marker, MarkerContent, MarkerIcon } from "@harbinger/ui/components/ui/marker";
import { Message, MessageContent, MessageGroup, MessageHeader } from "@harbinger/ui/components/ui/message";

// Events between messages: a day's start, a change someone made.
export default function MarkerInAThread() {
  return (
    <MessageGroup className="w-full max-w-lg gap-4">
      <Marker variant="separator">
        <MarkerContent>Monday</MarkerContent>
      </Marker>
      <Message>
        <MessageContent>
          <MessageHeader>Sam Rivera</MessageHeader>
          <Bubble variant="muted">
            <BubbleContent>I&apos;ll take this one.</BubbleContent>
          </Bubble>
        </MessageContent>
      </Message>
      <Marker>
        <MarkerIcon>
          <PencilIcon />
        </MarkerIcon>
        <MarkerContent>Sam changed the status to In review</MarkerContent>
      </Marker>
    </MessageGroup>
  );
}
