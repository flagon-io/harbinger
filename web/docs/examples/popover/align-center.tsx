import { Button } from "@harbinger/ui/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

export default function PopoverAlignCenter() {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" />}>Center</PopoverTrigger>
      <PopoverContent>Centered on the trigger, the default.</PopoverContent>
    </Popover>
  );
}
