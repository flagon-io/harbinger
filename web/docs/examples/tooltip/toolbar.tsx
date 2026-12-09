import { BoldIcon, ItalicIcon, LinkIcon } from "lucide-react";

import { Tooltip, TooltipContent, TooltipTrigger } from "@harbinger/ui/components/ui/tooltip";
import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

const tools = [
  { value: "bold", label: "Bold", Icon: BoldIcon },
  { value: "italic", label: "Italic", Icon: ItalicIcon },
  { value: "link", label: "Link", Icon: LinkIcon },
];

// A toolbar of icon buttons, each named by its aria-label and shown by its tooltip. The provider in the layout makes
// moving between them show each at once, without the delay again.
export default function TooltipToolbar() {
  return (
    <ToggleGroup multiple aria-label="Formatting">
      {tools.map(({ value, label, Icon }) => (
        <Tooltip key={value}>
          <TooltipTrigger render={<ToggleGroupItem value={value} aria-label={label} />}>
            <Icon />
          </TooltipTrigger>
          <TooltipContent>{label}</TooltipContent>
        </Tooltip>
      ))}
    </ToggleGroup>
  );
}
