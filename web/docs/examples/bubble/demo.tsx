import { Bubble, BubbleContent, BubbleGroup } from "@harbinger/ui/components/ui/bubble";

export default function BubbleDemo() {
  return (
    <div className="flex w-full max-w-md flex-col gap-4">
      <BubbleGroup>
        <Bubble variant="muted">
          <BubbleContent>Is the supplier agreement signed?</BubbleContent>
        </Bubble>
        <Bubble variant="muted">
          <BubbleContent>Finance needs it today.</BubbleContent>
        </Bubble>
      </BubbleGroup>
      <Bubble align="end">
        <BubbleContent>Signed this morning, it&apos;s in Files.</BubbleContent>
      </Bubble>
    </div>
  );
}
