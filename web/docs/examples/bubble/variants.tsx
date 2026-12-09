import { Bubble, BubbleContent } from "@harbinger/ui/components/ui/bubble";

const variants = ["default", "secondary", "muted", "tinted", "outline", "ghost", "destructive"] as const;

export default function BubbleVariants() {
  return (
    <div className="flex w-full max-w-md flex-col gap-2">
      {variants.map((variant) => (
        <Bubble key={variant} variant={variant}>
          <BubbleContent>{variant}</BubbleContent>
        </Bubble>
      ))}
    </div>
  );
}
