import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@harbinger/ui/components/ui/dialog";

// The corner's close button, there by default: for a dialog that only shows something.
export default function DialogCloseButton() {
  return (
    <Dialog>
      <DialogTrigger render={<Button variant="outline" />}>What&apos;s a workspace?</DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Workspaces</DialogTitle>
          <DialogDescription>
            A workspace holds a team&apos;s records, members and settings. You can belong to several, and switch between
            them from the sidebar.
          </DialogDescription>
        </DialogHeader>
      </DialogContent>
    </Dialog>
  );
}
