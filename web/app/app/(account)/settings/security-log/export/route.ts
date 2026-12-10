import type { NextRequest } from "next/server";

import { exportLog } from "@/app/_security-log/export";
import { currentUser, toSignIn } from "@/lib/api";

// Your security log, as filtered, to download: the page's Export menu links here (?format=json or csv).
export async function GET(req: NextRequest) {
  const user = await currentUser();
  if (!user) {
    return toSignIn("/settings/security-log");
  }
  return exportLog(req, "/users/me/security-events", "my", { kind: "user", userId: user.id });
}
