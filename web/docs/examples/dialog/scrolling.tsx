import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@harbinger/ui/components/ui/dialog";

const changes = Array.from({ length: 24 }, (_, i) => `Record ${i + 1} moved to “Done” by Sam Rivera`);

// Long content scrolls inside the dialog, its title and actions staying put.
export default function DialogScrolling() {
  return (
    <Dialog>
      <DialogTrigger render={<Button variant="outline" />}>Review 24 changes</DialogTrigger>
      <DialogContent className="max-h-[80svh] grid-rows-[auto_minmax(0,1fr)_auto]">
        <DialogHeader>
          <DialogTitle>Review changes</DialogTitle>
          <DialogDescription>Everything imported into Acme Supply this morning.</DialogDescription>
        </DialogHeader>
        <ul className="-mx-6 overflow-y-auto border-y px-6 py-2">
          {changes.map((change) => (
            <li key={change} className="py-1.5 text-muted-foreground">
              {change}
            </li>
          ))}
        </ul>
        <DialogFooter>
          <DialogClose render={<Button variant="outline" />}>Cancel</DialogClose>
          <DialogClose render={<Button />}>Apply changes</DialogClose>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
