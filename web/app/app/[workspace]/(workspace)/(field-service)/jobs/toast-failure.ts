import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { ALREADY_BOOKED } from "@/lib/jobs";

/** A failed change to a job as a toast: a technician booked then in its own words, the API's why under it. */
export function toastFailure(res: ActionResult & { ok: false }, title: string) {
  if (res.message.startsWith(ALREADY_BOOKED)) {
    toast.add({ title: ALREADY_BOOKED, description: res.message.slice(ALREADY_BOOKED.length + 2), type: "error" });
    return;
  }
  toast.add({ title, description: res.message, type: "error" });
}
