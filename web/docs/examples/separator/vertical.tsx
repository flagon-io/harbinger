import { Separator } from "@harbinger/ui/components/ui/separator";

export default function SeparatorVertical() {
  return (
    <div className="flex h-5 items-center gap-3">
      <span>Before</span>
      <Separator orientation="vertical" />
      <span>After</span>
    </div>
  );
}
