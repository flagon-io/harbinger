"use client";

import { useState } from "react";

import {
  Pagination,
  PaginationContent,
  PaginationItem,
  PaginationLink,
  PaginationNext,
  PaginationPrevious,
} from "@harbinger/ui/components/ui/pagination";

const pages = 4;

// Numbered pages, where the total is known: a small list read from one response, paged on the page.
export default function PaginationRecords() {
  const [page, setPage] = useState(1);
  const go = (to: number) => (event: React.MouseEvent) => {
    event.preventDefault();
    setPage(Math.min(pages, Math.max(1, to)));
  };
  return (
    <div className="flex w-full flex-col gap-4">
      <p className="text-center text-muted-foreground">
        Records {(page - 1) * 25 + 1}–{page * 25} of 100
      </p>
      <Pagination>
        <PaginationContent>
          <PaginationItem>
            <PaginationPrevious href="#" onClick={go(page - 1)} aria-disabled={page === 1} />
          </PaginationItem>
          {Array.from({ length: pages }, (_, i) => i + 1).map((n) => (
            <PaginationItem key={n}>
              <PaginationLink href="#" isActive={n === page} onClick={go(n)}>
                {n}
              </PaginationLink>
            </PaginationItem>
          ))}
          <PaginationItem>
            <PaginationNext href="#" onClick={go(page + 1)} aria-disabled={page === pages} />
          </PaginationItem>
        </PaginationContent>
      </Pagination>
    </div>
  );
}
