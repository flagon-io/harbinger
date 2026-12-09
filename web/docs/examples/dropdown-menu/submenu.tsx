import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

// A choice that needs a second list: moving a record to another workspace.
export default function DropdownMenuSubmenu() {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" />}>Record</DropdownMenuTrigger>
      <DropdownMenuContent className="w-48">
        <DropdownMenuItem>Edit</DropdownMenuItem>
        <DropdownMenuSub>
          <DropdownMenuSubTrigger>Move to</DropdownMenuSubTrigger>
          <DropdownMenuSubContent className="w-44">
            <DropdownMenuItem>Acme Supply</DropdownMenuItem>
            <DropdownMenuItem>Oak &amp; Iron</DropdownMenuItem>
            <DropdownMenuItem>Fieldstone Co.</DropdownMenuItem>
          </DropdownMenuSubContent>
        </DropdownMenuSub>
        <DropdownMenuItem disabled>Export (no access)</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
