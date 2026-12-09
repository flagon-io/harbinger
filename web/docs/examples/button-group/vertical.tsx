import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";

export default function ButtonGroupVertical() {
  return (
    <ButtonGroup orientation="vertical" aria-label="Move">
      <Button variant="outline">Move up</Button>
      <Button variant="outline">Move down</Button>
    </ButtonGroup>
  );
}
