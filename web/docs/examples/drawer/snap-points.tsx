import { Button } from "@harbinger/ui/components/ui/button";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "@harbinger/ui/components/ui/drawer";

const notes = Array.from({ length: 20 }, (_, i) => `Note ${i + 1} on “Spring planning”`);

// Snap points: it opens part of the way, and drags up to full height to show the rest.
export default function DrawerSnapPoints() {
  return (
    <Drawer snapPoints={[0.5, 1]} showSwipeHandle>
      <DrawerTrigger render={<Button variant="outline" />}>Show notes</DrawerTrigger>
      <DrawerContent>
        <DrawerHeader>
          <DrawerTitle>Notes</DrawerTitle>
          <DrawerDescription>Drag up to see them all.</DrawerDescription>
        </DrawerHeader>
        <ul className="overflow-y-auto px-4 pb-6">
          {notes.map((note) => (
            <li key={note} className="border-b py-2 text-muted-foreground last:border-b-0">
              {note}
            </li>
          ))}
        </ul>
      </DrawerContent>
    </Drawer>
  );
}
