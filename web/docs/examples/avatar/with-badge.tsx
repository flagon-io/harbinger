import { Avatar, AvatarBadge, AvatarFallback } from "@harbinger/ui/components/ui/avatar";

// A dot for presence. It's decoration: what it means is said in text beside it.
export default function AvatarWithBadge() {
  return (
    <div className="flex items-center gap-3">
      <Avatar>
        <AvatarFallback>JL</AvatarFallback>
        <AvatarBadge className="bg-emerald-500" aria-hidden />
      </Avatar>
      <span>
        Jordan Lee <span className="text-muted-foreground">· online</span>
      </span>
    </div>
  );
}
