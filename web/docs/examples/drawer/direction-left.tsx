import { Button } from "@harbinger/ui/components/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@harbinger/ui/components/ui/drawer";

export default function DrawerDirectionLeft() {
  return (
    <Drawer swipeDirection="left">
      <DrawerTrigger render={<Button variant="outline" />}>Left</DrawerTrigger>
      <DrawerContent>
        <DrawerHeader>
          <DrawerTitle>Workspaces</DrawerTitle>
          <DrawerDescription>Swipe left, or press Escape, to close.</DrawerDescription>
        </DrawerHeader>
      </DrawerContent>
    </Drawer>
  );
}
