"use client";

import { BookOpenIcon, LogOutIcon, SettingsIcon } from "lucide-react";
import Link from "next/link";
import { type ComponentProps, type ReactElement, type ReactNode, useTransition } from "react";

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

import { analytics } from "@harbinger/ui/lib/analytics";
import { cn } from "@harbinger/ui/lib/utils";

import { signOut } from "@/app/actions";
import { type Account, initials } from "@/lib/account";

export type { Account };

type Placement = Pick<ComponentProps<typeof DropdownMenuContent>, "side" | "align">;

// Your account, the same menu on every page you're signed in on, whatever opens it: who you are, your settings, the
// theme, the docs, and signing out. The site's header opens it from your avatar (AccountMenu); a workspace's sidebar
// from its footer (render and children, there). Wherever it is, it tells analytics who you are, by your ID alone, and
// forgets you as you sign out; what it shows of you is private (data-private), masked in session replay.
export function AccountMenuRoot({
  account,
  docs,
  render,
  children,
  side = "bottom",
  align = "end",
}: { account: Account; docs: string; render: ReactElement; children: ReactNode } & Placement) {
  const [pending, start] = useTransition();
  return (
    <DropdownMenu>
      <Identify userId={account.id} />
      <DropdownMenuTrigger render={render}>{children}</DropdownMenuTrigger>
      <DropdownMenuContent side={side} align={align} sideOffset={8} className="w-max max-w-80 min-w-64" data-private>
        <DropdownMenuGroup>
          <DropdownMenuLabel className="flex items-center gap-2.5 font-normal">
            <AccountAvatar account={account} />
            <AccountName account={account} />
          </DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuGroup>
          {/* Settings come in a later change; the way to them is where it'll be. */}
          <DropdownMenuItem render={<Link href="/settings" prefetch={false} />}>
            <SettingsIcon />
            Settings
          </DropdownMenuItem>
          <ThemeSubmenu />
          <DropdownMenuItem render={<a href={docs} />}>
            <BookOpenIcon />
            Docs
          </DropdownMenuItem>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={pending}
          onClick={() => {
            analytics.reset();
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

// The site's header's way in: your avatar. Its name says what it opens, and carries the initials it shows while
// there's no picture, so someone who clicks by saying what they see ("click SR") reaches it too.
export function AccountMenu({ account, docs }: { account: Account; docs: string }) {
  return (
    <AccountMenuRoot
      account={account}
      docs={docs}
      render={
        <Button
          variant="ghost"
          size="icon"
          className="rounded-full"
          aria-label={`Account, ${initials(account.name, account.email)}`}
        />
      }
    >
      <AccountAvatar account={account} />
    </AccountMenuRoot>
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
    <Avatar className={className} data-private>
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
    <span className="grid min-w-0 flex-1 text-left text-sm/tight" data-private>
      {account.name && <span className="truncate font-medium text-foreground">{account.name}</span>}
      <span className="truncate text-xs text-muted-foreground">{account.email}</span>
    </span>
  );
}
