import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@harbinger/ui/components/ui/dialog";

// A Close button in the footer instead of the corner: showCloseButton moves it.
export default function DialogFooterClose() {
  return (
    <Dialog>
      <DialogTrigger render={<Button variant="outline" />}>Keyboard shortcuts</DialogTrigger>
      <DialogContent showCloseButton={false}>
        <DialogHeader>
          <DialogTitle>Keyboard shortcuts</DialogTitle>
          <DialogDescription>Press ? anywhere to see these again.</DialogDescription>
        </DialogHeader>
        <dl className="grid grid-cols-[1fr_auto] gap-x-6 gap-y-2">
          <dt>Search</dt>
          <dd className="font-mono text-muted-foreground">Ctrl K</dd>
          <dt>New record</dt>
          <dd className="font-mono text-muted-foreground">C</dd>
        </dl>
        <DialogFooter showCloseButton />
      </DialogContent>
    </Dialog>
  );
}
