import { CopyButton } from "@harbinger/ui/components/copy-button";

export default function CopyButtonVariants() {
  return (
    <div className="flex items-center gap-2">
      <CopyButton value="acme-supply" label="Copy the slug (outline)" />
      <CopyButton value="acme-supply" label="Copy the slug (ghost)" variant="ghost" />
      <CopyButton value="acme-supply" label="Copy the slug (small)" size="icon-sm" />
      <CopyButton value="acme-supply" label="Copy the slug (extra small)" variant="ghost" size="icon-xs" />
    </div>
  );
}
