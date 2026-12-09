import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";

export default function AvatarSizes() {
  return (
    <div className="flex items-center gap-3">
      <Avatar size="sm">
        <AvatarFallback>SR</AvatarFallback>
      </Avatar>
      <Avatar>
        <AvatarFallback>SR</AvatarFallback>
      </Avatar>
      <Avatar size="lg">
        <AvatarFallback>SR</AvatarFallback>
      </Avatar>
    </div>
  );
}
