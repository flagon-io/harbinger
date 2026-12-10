import type { Metadata } from "next";

import { SecurityLog } from "@/app/_security-log/security-log";
import { currentUser, toSignIn } from "@/lib/api";
import { readFilter } from "@/lib/security-log";

import { SecurityLogHeader } from "./security-log-header";

export const metadata: Metadata = { title: "Security log" };

// Your own security log (GET /users/me/security-events), newest first, a page at a time, filtered by its address
// (?action=&from=&to=): what happened to your account, by whom, and exporting it. Yours alone, by your session.
export default async function SecurityLogPage({ searchParams }: PageProps<"/settings/security-log">) {
  const query = await searchParams;
  const user = await currentUser();
  if (!user) {
    return toSignIn("/settings/security-log");
  }
  const { filter, problems } = readFilter(query);
  return (
    <>
      <SecurityLogHeader />
      <SecurityLog
        base="/settings/security-log"
        path="/users/me/security-events"
        exportHref="/settings/security-log/export"
        log={{ kind: "user", userId: user.id }}
        filter={filter}
        problems={problems}
        cursor={typeof query.cursor === "string" && query.cursor !== "" ? query.cursor : undefined}
      />
    </>
  );
}
