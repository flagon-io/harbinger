import { Button } from "@harbinger/ui/components/ui/button";
import { Popover, PopoverContent, PopoverTrigger } from "@harbinger/ui/components/ui/popover";

// side picks the edge it opens from; it flips to the other side when there's no room.
export default function PopoverSideTop() {
  return (
    <Popover>
      <PopoverTrigger render={<Button variant="outline" />}>Top</PopoverTrigger>
      <PopoverContent side="top">Above the trigger.</PopoverContent>
    </Popover>
  );
}
