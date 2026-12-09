import { AuthLayoutFrame } from "./_auth/auth-layout";

// Signing in and up, and an app's consent screen: frameless on purpose, with no sidebar beside them. Signing in or up
// is one step with nothing else to do yet, and a consent screen asks one question, which nothing beside it should
// pull someone away from answering. Everything else signed in, outside a workspace, is in your account's frame
// ((account)/layout.tsx).
export default function AuthLayout({ children }: LayoutProps<"/">) {
  return <AuthLayoutFrame>{children}</AuthLayoutFrame>;
}
