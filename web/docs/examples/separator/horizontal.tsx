import { Separator } from "@harbinger/ui/components/ui/separator";

export default function SeparatorHorizontal() {
  return (
    <div className="flex w-full flex-col gap-3">
      <span>Above</span>
      <Separator />
      <span>Below</span>
    </div>
  );
}
