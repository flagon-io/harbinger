import { ChevronDownIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";

export default function ButtonGroupDemo() {
  return (
    <ButtonGroup aria-label="Record actions">
      <Button variant="outline">Edit</Button>
      <Button variant="outline">Duplicate</Button>
      <Button variant="outline" size="icon" aria-label="More actions">
        <ChevronDownIcon />
      </Button>
    </ButtonGroup>
  );
}
