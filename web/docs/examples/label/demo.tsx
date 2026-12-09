import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";

// The bare part: a <label> tied to its control by htmlFor and id. FormField and FieldLabel use it.
export default function LabelDemo() {
  return (
    <div className="flex w-full max-w-sm flex-col gap-2">
      <Label htmlFor="label-demo-name">Full name</Label>
      <Input id="label-demo-name" autoComplete="name" />
    </div>
  );
}
