import { Button } from "@harbinger/ui/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

export default function PopoverAlignEnd() {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" />}>End</PopoverTrigger>
      <PopoverContent align="end">Lined up with the trigger&apos;s end edge.</PopoverContent>
    </Popover>
  );
}
