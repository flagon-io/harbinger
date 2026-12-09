import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";

export default function ButtonGroupHorizontal() {
  return (
    <ButtonGroup aria-label="Range">
      <Button variant="outline">Day</Button>
      <Button variant="outline">Week</Button>
      <Button variant="outline">Month</Button>
    </ButtonGroup>
  );
}
