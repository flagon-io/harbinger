import { CloudOffIcon } from "lucide-react";

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogMedia,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@harbinger/ui/components/ui/alert-dialog";
import { Button } from "@harbinger/ui/components/ui/button";

// An icon beside the question, in AlertDialogMedia, when it helps tell the dialog apart at a glance.
export default function AlertDialogWithMedia() {
  return (
    <AlertDialog>
      <AlertDialogTrigger render={<Button variant="outline" />}>Work offline</AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogMedia>
            <CloudOffIcon aria-hidden />
          </AlertDialogMedia>
          <AlertDialogTitle>Work offline?</AlertDialogTitle>
          <AlertDialogDescription>
            Changes are kept on this device and sent when you&apos;re back online. Others won&apos;t see them until
            then.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Stay online</AlertDialogCancel>
          <AlertDialogAction>Work offline</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
