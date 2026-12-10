import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { BOOKED } from "@/lib/schedule";

/** A failed change to a booking as a toast: a booked time in its own words, the API's why under it. */
export function toastFailure(res: ActionResult & { ok: false }, title: string) {
  if (res.message.startsWith(BOOKED)) {
    toast.add({ title: BOOKED, description: res.message.slice(BOOKED.length + 2), type: "error" });
    return;
  }
  toast.add({ title, description: res.message, type: "error" });
}
