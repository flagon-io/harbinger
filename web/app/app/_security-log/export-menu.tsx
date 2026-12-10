"use client";

import { ChevronDownIcon, DownloadIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

import { EXPORT_LIMIT } from "@/lib/security-log";

// Exporting the log as it's filtered, as JSON (the API's own events) or CSV (a row each, in words): a download from the
// page's export route, which reads the log a page at a time, the newest EXPORT_LIMIT at most. href is that route with
// the page's filter; each format adds its own.
export function ExportMenu({ href }: { href: string }) {
  const sep = href.includes("?") ? "&" : "?";
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="outline" size="sm" />}>
        <DownloadIcon aria-hidden data-icon="inline-start" />
        Export
        <ChevronDownIcon aria-hidden data-icon="inline-end" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-max max-w-80 min-w-56">
        <DropdownMenuGroup>
          <DropdownMenuLabel>The newest {EXPORT_LIMIT.toLocaleString("en-US")}, as filtered</DropdownMenuLabel>
          <DropdownMenuItem render={<a href={`${href}${sep}format=json`} download />}>JSON</DropdownMenuItem>
          <DropdownMenuItem render={<a href={`${href}${sep}format=csv`} download />}>CSV</DropdownMenuItem>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
