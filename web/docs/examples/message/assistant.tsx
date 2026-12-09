import { SparklesIcon } from "lucide-react";

import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Message, MessageAvatar, MessageContent, MessageHeader } from "@harbinger/ui/components/ui/message";

// An assistant's answer reads as text on the page, not a bubble: the ghost variant, at full width.
export default function MessageAssistant() {
  return (
    <Message className="max-w-lg">
      <MessageAvatar className="size-8">
        <SparklesIcon aria-hidden className="size-4" />
      </MessageAvatar>
      <MessageContent>
        <MessageHeader>Assistant</MessageHeader>
        <Bubble variant="ghost">
          <BubbleContent>
            Acme Supply has 37 open tasks; 5 are due today, and 3 of those are Jordan&apos;s. Want me to list them?
          </BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}
