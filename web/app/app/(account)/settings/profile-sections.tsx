import Link from "next/link";
import type { ReactNode } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Item, ItemContent, ItemTitle } from "@harbinger/ui/components/ui/item";

import { SettingsHeader } from "./_settings/settings-header";

// The profile's words, known before the API answers: written once, for the page and its loading.tsx alike.
export function ProfileHeader() {
  return (
    <SettingsHeader title="Profile">
      <p>How people in your workspaces see you.</p>
    </SettingsHeader>
  );
}

export const pictureSection = {
  id: "picture",
  title: "Picture",
  description: "Shown beside your name, wherever you appear.",
} as const;

export const nameSection = {
  id: "name",
  title: "Name",
  description: "The name people in your workspaces see.",
} as const;

export const emailSection = {
  id: "email",
  title: "Email",
  description: "Where your account's own mail goes: sign-in codes and security notices.",
  action: (
    <Link href="/settings/emails" className={buttonVariants({ variant: "outline", size: "sm" })}>
      Manage emails
    </Link>
  ),
};

// The email's box, around the address or, while it loads, a line where it will be.
export function EmailBox({ children }: { children: ReactNode }) {
  return (
    <Item variant="outline">
      <ItemContent className="min-w-0">
        <ItemTitle className="break-all">{children}</ItemTitle>
      </ItemContent>
    </Item>
  );
}
