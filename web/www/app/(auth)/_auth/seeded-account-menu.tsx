"use client";

import { UsersRoundIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { InputGroupAddon, InputGroupButton } from "@harbinger/ui/components/ui/input-group";

import type { SeededAccount } from "@/lib/seeded-accounts";

// The seeded accounts (lib/seeded-accounts.ts), from a button at the end of the sign-in form's email field: choosing
// one fills in its email and password and signs in as them. Each says who it is, the situation it stands for and what it holds, so someone
// new to the project knows which to choose. Rendered only where there are seeded accounts: never in production.
export function SeededAccountMenu({
  accounts,
  onPick,
}: {
  accounts: readonly SeededAccount[];
  onPick: (account: SeededAccount) => void;
}) {
  return (
    <InputGroupAddon align="inline-end">
      <DropdownMenu>
        <DropdownMenuTrigger
          render={
            <InputGroupButton
              size="icon-xs"
              aria-label="Sign in as a seeded account"
              className="relative after:absolute after:-inset-2.5"
            />
          }
        >
          <UsersRoundIcon />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-80">
          <DropdownMenuGroup>
            <DropdownMenuLabel className="font-normal">Seeded accounts, never in production</DropdownMenuLabel>
            <DropdownMenuSeparator />
            {accounts.map((a) => (
              <DropdownMenuItem key={a.email} onClick={() => onPick(a)}>
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="flex items-center justify-between gap-2">
                    <span className="font-medium">{a.name}</span>
                    <Badge variant="secondary">{a.kind}</Badge>
                  </span>
                  <span className="truncate text-xs text-muted-foreground">{a.email}</span>
                  <span className="text-xs text-muted-foreground">{a.holds}</span>
                </span>
              </DropdownMenuItem>
            ))}
          </DropdownMenuGroup>
        </DropdownMenuContent>
      </DropdownMenu>
    </InputGroupAddon>
  );
}
