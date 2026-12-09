import { Badge } from "@harbinger/ui/components/ui/badge";

// Beside the name it qualifies, as the workspaces list shows your role in each.
export default function BadgeInATitle() {
  return (
    <div className="flex items-center gap-2">
      <span className="font-medium">Acme Supply</span>
      <Badge variant="secondary">Admin</Badge>
    </div>
  );
}
