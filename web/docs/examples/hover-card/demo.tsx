import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";
import { HoverCard, HoverCardContent, HoverCardTrigger } from "@harbinger/ui/components/ui/hover-card";

// More about a link, for someone pointing at it: the link still goes where it says without it.
export default function HoverCardDemo() {
  return (
    <p className="text-muted-foreground">
      Last changed by{" "}
      <HoverCard>
        <HoverCardTrigger href="#members" className="font-medium text-foreground underline underline-offset-4">
          Sam Rivera
        </HoverCardTrigger>
        <HoverCardContent className="flex gap-3">
          <Avatar>
            <AvatarFallback>SR</AvatarFallback>
          </Avatar>
          <div className="flex flex-col gap-1">
            <span className="font-medium">Sam Rivera</span>
            <span className="text-muted-foreground">Admin of Acme Supply</span>
            <span className="text-xs text-muted-foreground">Member since March 2026</span>
          </div>
        </HoverCardContent>
      </HoverCard>{" "}
      2 hours ago.
    </p>
  );
}
