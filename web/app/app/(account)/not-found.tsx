import { AuthNotFound } from "../(auth)/_auth/auth-not-found";
import { AccountNotFound } from "./_account/account-not-found";
import { inAccountShell } from "./_account/in-account-shell";

// A page of yours that finds nothing to show (an invitation's link that isn't one), in the frame the layout drew: your
// account's, beside its sidebar; the account pages' look without a session, saying nothing of what exists. Your
// settings have their own, beside this.
export default async function AccountGroupNotFound() {
  return (await inAccountShell()) ? <AccountNotFound /> : <AuthNotFound />;
}
