import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";
import {
  Message,
  MessageAvatar,
  MessageContent,
  MessageFooter,
  MessageGroup,
  MessageHeader,
} from "@harbinger/ui/components/ui/message";

// A record's comments: who said it, what they said, and when. Your own messages sit at the end.
export default function MessageDemo() {
  return (
    <MessageGroup className="w-full max-w-lg gap-6">
      <Message>
        <MessageAvatar>
          <Avatar>
            <AvatarFallback>PS</AvatarFallback>
          </Avatar>
        </MessageAvatar>
        <MessageContent>
          <MessageHeader>Priya Shah</MessageHeader>
          <Bubble variant="muted">
            <BubbleContent>Can someone confirm the delivery address before Friday?</BubbleContent>
          </Bubble>
          <MessageFooter>9:12 AM</MessageFooter>
        </MessageContent>
      </Message>
      <Message align="end">
        <MessageContent>
          <Bubble>
            <BubbleContent>Done: it&apos;s the warehouse on Fifth Street.</BubbleContent>
          </Bubble>
          <MessageFooter>9:20 AM</MessageFooter>
        </MessageContent>
      </Message>
    </MessageGroup>
  );
}
