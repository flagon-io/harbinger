"use client";

import { ArrowRightLeftIcon, CalendarIcon } from "lucide-react";
import Link from "next/link";
import { type DragEvent, useState } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { Empty, EmptyDescription, EmptyHeader } from "@harbinger/ui/components/ui/empty";
import { toast } from "@harbinger/ui/components/ui/toast";

import { AccountAvatar } from "@/app/_shell/account-menu";
import type { Account } from "@/lib/account";
import { displayName } from "@/lib/account";
import { type Deal, type Pipeline, byStage, dealCount, formatDay, formatMoney, totals } from "@/lib/sales";

import { moveDeal } from "./actions";

/** A deal as its card shows it: with its customer's name and its owner, found by the page. */
export type BoardDeal = Deal & { customerName?: string; owner?: Account };

// A pipeline's board: a column for each of its stages, in order, each with its deals, how many and what they add up
// to (a total for each currency, never added across them). A deal moves to another stage by dragging its card to the
// column, or, from the keyboard or a phone, from its card's Move menu; it moves at once, and back again with a toast
// saying why if the API refuses. Wider than a phone, the board scrolls sideways, by keyboard too.
export function Board({
  slug,
  workspaceId,
  pipeline,
  deals: initial,
}: {
  slug: string;
  workspaceId: string;
  pipeline: Pipeline;
  deals: readonly BoardDeal[];
}) {
  // Each deal's stage as it's been moved here, ahead of the page being drawn again with the API's answer.
  const [moved, setMoved] = useState<Record<string, string>>({});
  const [dragging, setDragging] = useState<string>();
  const [over, setOver] = useState<string>();
  const deals = initial.map((d) => (moved[d.id] ? { ...d, stage: moved[d.id] } : d));
  const columns = byStage(pipeline, deals);

  async function move(deal: BoardDeal, stage: string) {
    const from = moved[deal.id] ?? deal.stage;
    if (from === stage) {
      return;
    }
    const label = pipeline.stages.find((s) => s.key === stage)?.label ?? stage;
    setMoved((m) => ({ ...m, [deal.id]: stage }));
    const res = await moveDeal(workspaceId, deal.id, stage);
    if (res.ok) {
      toast.add({ title: `${deal.name} is in ${label}`, type: "success" });
    } else {
      setMoved((m) => ({ ...m, [deal.id]: from }));
      toast.add({ title: `${deal.name} wasn't moved`, description: res.message, type: "error" });
    }
  }

  function drop(event: DragEvent, stage: string) {
    event.preventDefault();
    setOver(undefined);
    const deal = deals.find((d) => d.id === event.dataTransfer.getData("text/plain"));
    if (deal) {
      void move(deal, stage);
    }
  }

  return (
    <div
      role="region"
      aria-label={`${pipeline.name} board`}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex -- a region wider than the screen: focused, the arrow keys scroll it
      tabIndex={0}
      className="relative -mx-4 overflow-x-auto px-4 pb-4 outline-none focus-visible:ring-3 focus-visible:ring-ring/50 md:mx-0 md:px-0"
    >
      <div className="flex w-max gap-4">
        {pipeline.stages.map((stage) => {
          const inStage = columns.get(stage.key) ?? [];
          const headingId = `stage-${stage.key}`;
          const sum = totals(inStage);
          return (
            // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- a drop target for the mouse; each card's Move menu does the same from the keyboard
            <section
              key={stage.key}
              aria-labelledby={headingId}
              onDragOver={(e) => {
                if (dragging) {
                  e.preventDefault();
                  setOver(stage.key);
                }
              }}
              onDragLeave={() => setOver((o) => (o === stage.key ? undefined : o))}
              onDrop={(e) => drop(e, stage.key)}
              className="w-72 shrink-0"
            >
              <Card size="sm" data-over={over === stage.key || undefined} className="h-full data-over:ring-ring">
                <CardHeader>
                  <CardTitle>
                    <h2 id={headingId} className="truncate">
                      {stage.label}
                    </h2>
                  </CardTitle>
                  <CardDescription className="tabular-nums">
                    {sum.length > 0
                      ? sum.map((m) => formatMoney(m, "en-US", true)).join(" + ")
                      : dealCount(inStage.length)}
                  </CardDescription>
                  <CardAction>
                    <Badge variant="secondary">{inStage.length}</Badge>
                  </CardAction>
                </CardHeader>
                <CardContent>
                  {inStage.length === 0 ? (
                    <Empty className="border">
                      <EmptyHeader>
                        <EmptyDescription>No deals here</EmptyDescription>
                      </EmptyHeader>
                    </Empty>
                  ) : (
                    <ul aria-label={`Deals in ${stage.label}`} className="flex flex-col gap-2">
                      {inStage.map((deal) => (
                        // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- dragged with the mouse; its Move menu does the same from the keyboard
                        <li
                          key={deal.id}
                          draggable
                          onDragStart={(e) => {
                            e.dataTransfer.setData("text/plain", deal.id);
                            e.dataTransfer.effectAllowed = "move";
                            setDragging(deal.id);
                          }}
                          onDragEnd={() => {
                            setDragging(undefined);
                            setOver(undefined);
                          }}
                          data-dragging={dragging === deal.id || undefined}
                          className="cursor-grab data-dragging:opacity-50"
                        >
                          <Card size="sm">
                            <CardHeader>
                              <CardTitle className="wrap-break-word">
                                <Link
                                  href={`/${slug}/sales/deals/${deal.id}`}
                                  className="underline-offset-4 hover:underline"
                                >
                                  {deal.name}
                                </Link>
                              </CardTitle>
                              {deal.customerName && (
                                <CardDescription className="truncate">{deal.customerName}</CardDescription>
                              )}
                              <CardAction>
                                <MoveMenu pipeline={pipeline} deal={deal} onMove={(stage) => void move(deal, stage)} />
                              </CardAction>
                            </CardHeader>
                            <CardContent>
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-medium tabular-nums">
                                  {deal.value ? (
                                    formatMoney(deal.value, "en-US", true)
                                  ) : (
                                    <span className="text-muted-foreground">No value</span>
                                  )}
                                </span>
                                <span className="flex items-center gap-2">
                                  {deal.expected_close_on && (
                                    <span className="flex items-center gap-1 text-muted-foreground">
                                      <CalendarIcon aria-hidden className="size-3" />
                                      <span className="sr-only">Expected to close</span>
                                      {formatDay(deal.expected_close_on)}
                                    </span>
                                  )}
                                  {deal.owner && (
                                    <span title={displayName(deal.owner.name, deal.owner.email)}>
                                      <AccountAvatar account={deal.owner} className="size-5" />
                                      <span className="sr-only">
                                        Owned by {displayName(deal.owner.name, deal.owner.email)}
                                      </span>
                                    </span>
                                  )}
                                </span>
                              </div>
                            </CardContent>
                          </Card>
                        </li>
                      ))}
                    </ul>
                  )}
                </CardContent>
              </Card>
            </section>
          );
        })}
      </div>
    </div>
  );
}

// A card's way to another stage without dragging: a menu of the pipeline's stages, the deal's own checked.
function MoveMenu({ pipeline, deal, onMove }: { pipeline: Pipeline; deal: Deal; onMove: (stage: string) => void }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button variant="ghost" size="icon-xs" aria-label={`Move ${deal.name}`} title="Move to another stage" />
        }
      >
        <ArrowRightLeftIcon />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44">
        <DropdownMenuGroup>
          <DropdownMenuLabel>Move to</DropdownMenuLabel>
          <DropdownMenuRadioGroup value={deal.stage} onValueChange={(v) => typeof v === "string" && onMove(v)}>
            {pipeline.stages.map((s) => (
              <DropdownMenuRadioItem key={s.key} value={s.key} closeOnClick>
                {s.label}
              </DropdownMenuRadioItem>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
