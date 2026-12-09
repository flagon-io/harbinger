import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup, ButtonGroupText } from "@harbinger/ui/components/ui/button-group";

// A pager's count between its buttons.
export default function ButtonGroupWithText() {
  return (
    <ButtonGroup aria-label="Pages">
      <Button variant="outline">Previous</Button>
      <ButtonGroupText>Page 2 of 8</ButtonGroupText>
      <Button variant="outline">Next</Button>
    </ButtonGroup>
  );
}
