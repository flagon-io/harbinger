import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { Label } from "@harbinger/ui/components/ui/label";

// Beside a checkbox, the label is clickable too: pressing the text checks the box.
export default function LabelWithCheckbox() {
  return (
    <div className="flex items-center gap-2">
      <Checkbox id="label-remember" />
      <Label htmlFor="label-remember">Keep me signed in on this device</Label>
    </div>
  );
}
