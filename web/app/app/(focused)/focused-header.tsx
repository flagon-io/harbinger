"use client";

import { ArrowLeftIcon } from "lucide-react";
import Link from "next/link";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { cn } from "@harbinger/ui/lib/utils";

import { AccountAvatar, AccountMenuRoot, type Account } from "@/app/_shell/account-menu";

// The way out of a focused page, beside the wordmark: an arrow and where it goes, the words dropped on a phone, the
// link keeping them as its name.
export function WayOut({ href, label }: { href: string; label: string }) {
  return (
    <Link
      href={href}
      aria-label={label}
      className={cn(buttonVariants({ variant: "ghost" }), "max-w-64 text-muted-foreground max-sm:size-11")}
    >
      <ArrowLeftIcon aria-hidden />
      <span className="truncate max-sm:hidden">{label}</span>
    </Link>
  );
}

// Your account menu, opened from your picture, as everywhere else you're signed in.
export function AccountButton({ account, docs }: { account: Account; docs: string | null }) {
  return (
    <AccountMenuRoot
      account={account}
      docs={docs}
      render={<Button variant="ghost" size="icon" className="rounded-full max-sm:size-11" />}
    >
      {/* Named for what it opens, in its own text: the initials are only its picture. */}
      <span aria-hidden="true" className="contents">
        <AccountAvatar account={account} className="size-8" />
      </span>
      <span className="sr-only">Your account</span>
    </AccountMenuRoot>
  );
}
