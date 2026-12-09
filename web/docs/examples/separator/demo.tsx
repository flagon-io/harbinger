import { Separator } from "@harbinger/ui/components/ui/separator";

export default function SeparatorDemo() {
  return (
    <div className="w-full max-w-sm">
      <div className="flex flex-col gap-1">
        <h2 className="font-medium">Acme Supply</h2>
        <p className="text-muted-foreground">12 members · Created Dec 8, 2026</p>
      </div>
      <Separator className="my-4" />
      <div className="flex h-5 items-center gap-4">
        <span>Records</span>
        <Separator orientation="vertical" />
        <span>Members</span>
        <Separator orientation="vertical" />
        <span>Settings</span>
      </div>
    </div>
  );
}
