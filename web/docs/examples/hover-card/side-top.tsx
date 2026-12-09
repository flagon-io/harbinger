import { HoverCard, HoverCardContent, HoverCardTrigger } from "@harbinger/ui/components/ui/hover-card";

export default function HoverCardSideTop() {
  return (
    <HoverCard>
      <HoverCardTrigger href="#workspace" className="font-medium underline underline-offset-4">
        Acme Supply
      </HoverCardTrigger>
      <HoverCardContent side="top">12 members, 3,410 records.</HoverCardContent>
    </HoverCard>
  );
}
