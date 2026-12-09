import { Button } from "@harbinger/ui/components/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@harbinger/ui/components/ui/drawer";

export default function DrawerDirectionDown() {
  return (
    <Drawer>
      <DrawerTrigger render={<Button variant="outline" />}>Bottom</DrawerTrigger>
      <DrawerContent>
        <DrawerHeader>
          <DrawerTitle>Filters</DrawerTitle>
          <DrawerDescription>Swipe down, or press Escape, to close.</DrawerDescription>
        </DrawerHeader>
      </DrawerContent>
    </Drawer>
  );
}
