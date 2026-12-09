import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Message, MessageContent } from "@harbinger/ui/components/ui/message";

export default function MessageEnd() {
  return (
    <Message align="end">
      <MessageContent>
        <Bubble>
          <BubbleContent>Your own.</BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}
