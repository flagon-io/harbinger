import { Bubble, BubbleContent, BubbleReactions } from "@harbinger/ui/components/ui/bubble";

// Reactions sit on the bubble's edge; give them a name a screen reader can say.
export default function BubbleReactionsExample() {
  return (
    <div className="pb-4">
      <Bubble variant="muted">
        <BubbleContent>The new price list is live.</BubbleContent>
        <BubbleReactions aria-label="Reactions: thumbs up, 3">👍 3</BubbleReactions>
      </Bubble>
    </div>
  );
}
