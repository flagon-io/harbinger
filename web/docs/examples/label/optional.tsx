import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";

// Most fields are required, so it's the optional one that says so, in the label, where it's read with the name.
export default function LabelOptional() {
  return (
    <div className="flex w-full max-w-sm flex-col gap-2">
      <Label htmlFor="label-optional-phone">
        Phone <span className="font-normal text-muted-foreground">(optional)</span>
      </Label>
      <Input id="label-optional-phone" type="tel" autoComplete="tel" />
    </div>
  );
}
