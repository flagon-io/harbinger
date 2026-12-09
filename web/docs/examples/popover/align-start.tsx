import { Button } from "@harbinger/ui/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

export default function PopoverAlignStart() {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" />}>Start</PopoverTrigger>
      <PopoverContent align="start">Lined up with the trigger&apos;s start edge.</PopoverContent>
    </Popover>
  );
}
