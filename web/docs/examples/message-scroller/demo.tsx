"use client";

import { useState } from "react";

import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Button } from "@harbinger/ui/components/ui/button";
import { Message, MessageContent, MessageHeader } from "@harbinger/ui/components/ui/message";
import {
  MessageScroller,
  MessageScrollerButton,
  MessageScrollerContent,
  MessageScrollerItem,
  MessageScrollerProvider,
  MessageScrollerViewport,
} from "@harbinger/ui/components/ui/message-scroller";

const seed = [
  { id: "1", from: "Priya Shah", text: "Morning! Is the quarterly review on the agenda?" },
  { id: "2", from: "Sam Rivera", text: "It is, second item." },
  { id: "3", from: "Priya Shah", text: "Great. I'll attach last quarter's figures." },
  { id: "4", from: "Jordan Lee", text: "I can present the supplier update after it." },
  { id: "5", from: "Sam Rivera", text: "Perfect, I'll add you." },
  { id: "6", from: "Priya Shah", text: "Figures attached to the record." },
];

// A thread in a box of its own height: it opens at the newest message, follows new ones as they arrive while you're
// at the end, and offers a button back down when you've scrolled up.
export default function MessageScrollerDemo() {
  const [messages, setMessages] = useState(seed);
  return (
    <div className="flex w-full max-w-lg flex-col gap-3">
      <div className="h-72 rounded-lg border">
        <MessageScrollerProvider autoScroll>
          <MessageScroller>
            <MessageScrollerViewport aria-label="Comments on Quarterly review" className="p-4">
              <MessageScrollerContent className="gap-4">
                {messages.map((m) => (
                  <MessageScrollerItem key={m.id} messageId={m.id}>
                    <Message>
                      <MessageContent>
                        <MessageHeader>{m.from}</MessageHeader>
                        <Bubble variant="muted">
                          <BubbleContent>{m.text}</BubbleContent>
                        </Bubble>
                      </MessageContent>
                    </Message>
                  </MessageScrollerItem>
                ))}
              </MessageScrollerContent>
            </MessageScrollerViewport>
            <MessageScrollerButton />
          </MessageScroller>
        </MessageScrollerProvider>
      </div>
      <Button
        variant="outline"
        className="self-end"
        onClick={() =>
          setMessages((list) => [
            ...list,
            { id: String(list.length + 1), from: "Jordan Lee", text: `New comment ${list.length + 1}` },
          ])
        }
      >
        Add a comment
      </Button>
    </div>
  );
}
