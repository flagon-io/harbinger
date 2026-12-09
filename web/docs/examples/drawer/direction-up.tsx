import { Button } from "@harbinger/ui/components/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@harbinger/ui/components/ui/drawer";

export default function DrawerDirectionUp() {
  return (
    <Drawer swipeDirection="up">
      <DrawerTrigger render={<Button variant="outline" />}>Top</DrawerTrigger>
      <DrawerContent>
        <DrawerHeader>
          <DrawerTitle>Announcements</DrawerTitle>
          <DrawerDescription>Swipe up, or press Escape, to close.</DrawerDescription>
        </DrawerHeader>
      </DrawerContent>
    </Drawer>
  );
}
