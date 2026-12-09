import { AuthLayoutFrame } from "../(auth)/_auth/auth-layout";
import { AccountShell } from "./_account/account-shell";
import { inAccountShell } from "./_account/in-account-shell";

// The pages that are yours, in no workspace: your settings, making a workspace (/new) and an invitation to you, in
// your account's frame (AccountShell), with what's yours always a click away. Without a session there's nothing of
// yours to show: the account pages' frame instead, where an invitation asks you to sign in or up and every other page
// sends you to. Decided by the cookie alone, so the frame is drawn at once; a session the API refuses is sent to sign
// in from the frame.
export default async function AccountLayout({ children }: LayoutProps<"/">) {
  if (!(await inAccountShell())) {
    return <AuthLayoutFrame>{children}</AuthLayoutFrame>;
  }
  return <AccountShell>{children}</AccountShell>;
}
