import { Button } from "@harbinger/ui/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@harbinger/ui/components/ui/sheet";

export default function SheetSideTop() {
  return (
    <Sheet>
      <SheetTrigger render={<Button variant="outline" />}>Open from the top</SheetTrigger>
      <SheetContent side="top">
        <SheetHeader>
          <SheetTitle>Activity</SheetTitle>
          <SheetDescription>The latest changes in Acme Supply.</SheetDescription>
        </SheetHeader>
      </SheetContent>
    </Sheet>
  );
}
