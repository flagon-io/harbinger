import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import { Message, MessageAvatar, MessageContent, MessageHeader } from "@harbinger/ui/components/ui/message";

export default function MessageStart() {
  return (
    <Message>
      <MessageAvatar>
        <Avatar size="sm">
          <AvatarFallback>SR</AvatarFallback>
        </Avatar>
      </MessageAvatar>
      <MessageContent>
        <MessageHeader>Sam Rivera</MessageHeader>
        <Bubble variant="muted">
          <BubbleContent>Someone else&apos;s message.</BubbleContent>
        </Bubble>
      </MessageContent>
    </Message>
  );
}
