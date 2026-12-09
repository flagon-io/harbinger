import { Badge } from "@harbinger/ui/components/ui/badge";

export default function BadgeDemo() {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Badge>Owner</Badge>
      <Badge variant="secondary">Member</Badge>
      <Badge variant="outline">Draft</Badge>
      <Badge variant="destructive">Expired</Badge>
    </div>
  );
}
