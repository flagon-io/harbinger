"use client";

import {
  ArrowUpRightIcon,
  CheckIcon,
  ChevronDownIcon,
  CodeIcon,
  CopyIcon,
  FileTextIcon,
  LinkIcon,
  MessageSquareIcon,
  PencilIcon,
  XIcon,
} from "lucide-react";
import { type ReactNode, useEffect, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { ButtonGroup } from "@harbinger/ui/components/ui/button-group";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";

import { type Assistant, askUrl, assistants } from "@/lib/assistants";
import type { PageFile } from "@/lib/page-file";

import { ClaudeIcon, MarkdownIcon } from "./page-icons";

type Status = "idle" | "copied" | "failed";

const assistantIcons: Record<Assistant["id"], ReactNode> = {
  claude: <ClaudeIcon />,
  // There's no logo of its own to draw (its maker had it taken out of the open icon sets), so a speech bubble.
  chatgpt: <MessageSquareIcon />,
};

// What can be done with a page, at its title's right: copy it as markdown, for pasting into an assistant, and from its
// menu copy its link, read it as markdown, or hand it to an assistant by its address. A team page (lib/page-file.ts)
// has its file's actions too: Edit beside the menu, and in it, opening the file in the editor here (running locally)
// and copying its path, for an agent or a teammate. On a phone the buttons keep their icons and lose their labels, so
// the title keeps the room beside them.
export function PageActions({
  markdownUrl,
  pageUrl,
  file,
}: {
  /** the page as markdown, on this site: /platform/tenancy.md */
  markdownUrl: string;
  /** the page's own address, absolute, as the assistants are given it */
  pageUrl: string;
  file?: PageFile;
}) {
  const [page, setPage] = useStatus();
  const [link, setLink] = useStatus();
  const [path, setPath] = useStatus();

  const copyPage = () =>
    copy(async () => {
      const res = await fetch(markdownUrl);
      if (!res.ok) throw new Error(String(res.status));
      return res.text();
    }, setPage);
  const pageLabel = label(page, "Copy page");

  return (
    <div className="flex items-center gap-2">
      {file && (
        <Button
          variant="outline"
          size="sm"
          render={<a href={file.editUrl} target="_blank" rel="noreferrer" />}
          nativeButton={false}
        >
          <PencilIcon data-icon="inline-start" />
          <span className="max-sm:sr-only">Edit</span>
        </Button>
      )}
      <ButtonGroup>
        <Button variant="outline" size="sm" onClick={copyPage}>
          <StatusIcon status={page} idle={<CopyIcon data-icon="inline-start" />} />
          <span className="max-sm:sr-only" aria-live="polite">
            {pageLabel}
          </span>
        </Button>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button variant="outline" size="icon-sm" aria-label="More ways to use this page" />}
          >
            <ChevronDownIcon className="transition-transform group-data-popup-open/button:rotate-180" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-72 p-1.5">
            <DropdownMenuGroup>
              <Action
                icon={<StatusIcon status={page} idle={<CopyIcon />} />}
                title={pageLabel}
                description="As markdown, for an assistant"
                onClick={copyPage}
              />
              <Action
                icon={<StatusIcon status={link} idle={<LinkIcon />} />}
                title={label(link, "Copy link")}
                description="This page's address"
                onClick={() => copy(() => window.location.href.split("#")[0], setLink)}
              />
              <Action
                icon={<MarkdownIcon />}
                title="View as markdown"
                description="This page as plain text"
                href={markdownUrl}
              />
            </DropdownMenuGroup>
            {assistants.length > 0 && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuGroup>
                  {assistants.map((a) => (
                    <Action
                      key={a.id}
                      icon={assistantIcons[a.id]}
                      title={a.title}
                      description={a.description}
                      href={askUrl(a, `${pageUrl}.md`)}
                    />
                  ))}
                </DropdownMenuGroup>
              </>
            )}
            {file && (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuGroup>
                  {file.editorUrl && (
                    <Action
                      icon={<CodeIcon />}
                      title="Open in editor"
                      description="This page's file, on this machine"
                      href={file.editorUrl}
                    />
                  )}
                  <Action
                    icon={<StatusIcon status={path} idle={<FileTextIcon />} />}
                    title={label(path, "Copy file path")}
                    description="Where it is in the repository"
                    onClick={() => copy(() => file.path, setPath)}
                  />
                </DropdownMenuGroup>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      </ButtonGroup>
    </div>
  );
}

// An entry with its icon in a tile, a title and a line on what it does. One that copies stays open, to say it worked;
// a link leaves for a new tab, marked with an arrow, except the editor's, which hands off to the app.
function Action({
  icon,
  title,
  description,
  href,
  onClick,
}: {
  icon: ReactNode;
  title: string;
  description: string;
  href?: string;
  onClick?: () => void;
}) {
  const external = href !== undefined && !href.startsWith("vscode:");
  return (
    <DropdownMenuItem
      className="gap-3 px-2 py-1.5"
      {...(href
        ? { render: <a href={href} {...(external && { target: "_blank", rel: "noreferrer" })} /> }
        : { onClick, closeOnClick: false })}
    >
      <span className="flex size-8 shrink-0 items-center justify-center rounded-md border bg-background text-foreground">
        {icon}
      </span>
      <span className="flex min-w-0 flex-col">
        <span className="flex items-center gap-1 font-medium">
          {title}
          {external && <ArrowUpRightIcon className="size-3.5 text-muted-foreground" aria-hidden="true" />}
        </span>
        <span className="text-xs text-muted-foreground">{description}</span>
      </span>
    </DropdownMenuItem>
  );
}

function StatusIcon({ status, idle }: { status: Status; idle: ReactNode }) {
  if (status === "copied") return <CheckIcon data-icon="inline-start" />;
  if (status === "failed") return <XIcon data-icon="inline-start" />;
  return idle;
}

function label(status: Status, idle: string): string {
  return status === "copied" ? "Copied" : status === "failed" ? "Couldn't copy" : idle;
}

async function copy(text: () => string | Promise<string>, set: (s: Status) => void) {
  try {
    await navigator.clipboard.writeText(await text());
    set("copied");
  } catch {
    set("failed");
  }
}

// A copy's outcome, back to idle two seconds after, so the label can say it worked (or didn't) and then step aside.
function useStatus() {
  const [status, set] = useState<Status>("idle");
  useEffect(() => {
    if (status === "idle") return;
    const t = setTimeout(() => set("idle"), 2000);
    return () => clearTimeout(t);
  }, [status]);
  return [status, set] as const;
}
