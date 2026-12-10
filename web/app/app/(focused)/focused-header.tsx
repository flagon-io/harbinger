"use client";

import { ArrowLeftIcon } from "lucide-react";
import Link from "next/link";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { cn } from "@harbinger/ui/lib/utils";

// The way out of a focused page, beside your account at the header's end: an arrow and where it goes, the words
// dropped on a phone, the link keeping them as its name.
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
