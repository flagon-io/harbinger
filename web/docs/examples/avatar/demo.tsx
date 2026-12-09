import { Avatar, AvatarFallback } from "@harbinger/ui/components/ui/avatar";

export default function AvatarDemo() {
  return (
    <div className="flex items-center gap-3">
      <Avatar size="lg">
        <AvatarFallback>SR</AvatarFallback>
      </Avatar>
      <div className="flex flex-col">
        <span className="font-medium">Sam Rivera</span>
        <span className="text-muted-foreground">sam@acme.example</span>
      </div>
    </div>
  );
}
