"use client";

import { BookOpenIcon, LogOutIcon, SettingsIcon } from "lucide-react";
import Link from "next/link";
import { useTransition } from "react";

import { Identify } from "@harbinger/ui/lib/analytics-react";
import { ThemeSubmenu } from "@harbinger/ui/components/theme-toggle";
import { Avatar, AvatarFallback, AvatarImage } from "@harbinger/ui/components/ui/avatar";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { analytics } from "@harbinger/ui/lib/analytics";
import { cn } from "@harbinger/ui/lib/utils";
import { tapSize } from "@harbinger/ui/lib/tap";

import { signOut } from "@/app/actions";
import { type Account, initials } from "@/lib/account";
import { forgetRecentsHere } from "@/lib/recents";

export type { Account };

// Your account, the same menu on every page you're signed in on, opened from one place: your picture at the top
// right of the page's header, a workspace's, its settings', your settings' and a focused page's alike, on a phone as
// on a desktop. Never from a sidebar: a sidebar holds a workspace's pages or your settings', and the workspace
// switcher, never what's personal. The menu has who you are, your settings, the theme, the docs (where the install has
// them), and signing out; it opens below the picture, its end to the picture's. The button is a finger's 44 pixels
// wherever the sidebar is a sheet, as the button opening that sheet is. It tells analytics who you are, by your ID
// alone, and forgets you as you sign out.
export function AccountButton({ account, docs }: { account: Account; docs: string | null }) {
  const [pending, start] = useTransition();
  return (
    <DropdownMenu>
      <Identify userId={account.id} />
      <DropdownMenuTrigger
        render={<Button variant="ghost" size="icon" className={cn("rounded-full", tapSize)} />}
        data-account-menu=""
      >
        {/* Named for what it opens, in its own text: the initials are only its picture. */}
        <span aria-hidden="true" className="contents">
          <AccountAvatar account={account} className="size-8" />
        </span>
        <span className="sr-only">Your account</span>
      </DropdownMenuTrigger>
      <DropdownMenuContent side="bottom" align="end" sideOffset={8} className="w-max max-w-80 min-w-64">
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex items-center gap-2.5">
            <AccountAvatar account={account} />
            <AccountName account={account} />
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          {/* Settings come in a later change; the way to them is where it'll be. */}
          <DropdownMenuItem render={<Link href="/settings/profile" prefetch={false} />}>
            <SettingsIcon />
            Settings
          </DropdownMenuItem>
          <ThemeSubmenu />
          {docs && (
            <DropdownMenuItem render={<a href={docs} />}>
              <BookOpenIcon />
              Docs
            </DropdownMenuItem>
          )}
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={pending}
          onClick={() => {
            analytics.reset();
            forgetRecentsHere();
            start(() => signOut());
          }}
        >
          <LogOutIcon />
          Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

// The account button while who you are streams in: the button's size, so the header never shifts as it arrives.
export function AccountButtonSkeleton() {
  return (
    <span aria-hidden data-skeleton="account" className={cn("flex size-9 items-center justify-center", tapSize)}>
      <Skeleton className="size-8 rounded-full" />
    </span>
  );
}

// Your picture in a circle, from the URL the API gave, as it gave it; your initials while it loads, or without one,
// in the brand's tint as a tile's (data-tile), so they keep their colors in any row they sit in, highlighted or not.
export function AccountAvatar({
  account,
  className,
  large = false,
}: {
  account: Account;
  className?: string;
  /** the initials sized for a large avatar (a profile's) */
  large?: boolean;
}) {
  return (
    <Avatar className={className}>
      {account.avatar_url && <AvatarImage src={account.avatar_url} alt="" />}
      <AvatarFallback data-tile="tint" className={cn("font-medium", large ? "text-3xl" : "text-xs")}>
        {initials(account.name, account.email)}
      </AvatarFallback>
    </Avatar>
  );
}

// Your name over your email, each cut short rather than wrapped; just the email when you've given no name.
export function AccountName({ account }: { account: Account }) {
  return (
    <span className="grid min-w-0 flex-1 text-left text-sm/tight">
      {account.name && <span className="truncate font-medium text-foreground">{account.name}</span>}
      <span className="truncate text-xs text-muted-foreground">{account.email}</span>
    </span>
  );
}
