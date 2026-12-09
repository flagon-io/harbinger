import { SearchIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";
import { Input } from "@harbinger/ui/components/ui/input";

// A search box and its button, joined. The input still needs its name: here, an aria-label.
export default function ButtonGroupWithInput() {
  return (
    <ButtonGroup className="w-full max-w-sm">
      <Input aria-label="Search records" placeholder="Search records" />
      <Button variant="outline" size="icon" aria-label="Search">
        <SearchIcon />
      </Button>
    </ButtonGroup>
  );
}
