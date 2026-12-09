import { ScrollArea } from "@harbinger/ui/components/ui/scroll-area";
import { Separator } from "@harbinger/ui/components/ui/separator";

const members = Array.from({ length: 24 }, (_, i) => `Member ${i + 1}`);

// A list taller than its box scrolls within it, with a scrollbar drawn in the design system's colors.
export default function ScrollAreaDemo() {
  return (
    <ScrollArea className="h-64 w-56 rounded-md border">
      <div className="p-4">
        <h4 className="mb-4 font-medium">Acme Supply&apos;s members</h4>
        {members.map((name) => (
          <div key={name}>
            <div className="py-2">{name}</div>
            <Separator />
          </div>
        ))}
      </div>
    </ScrollArea>
  );
}
