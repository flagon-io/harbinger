"use client";

import { AtSignIcon } from "lucide-react";
import { type FormEvent, type KeyboardEvent, useEffect, useId, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError } from "@harbinger/ui/components/ui/field";
import { Kbd } from "@harbinger/ui/components/ui/kbd";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { MAX_COMMENT, activeMention, insertMention, matchPeople } from "@/lib/comments";
import { errorFor, formMessage } from "@/lib/forms";
import type { Person } from "@/lib/record-life";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

/** Someone the picker offers: a member or a team, with what they are. */
export type Mentionable = Person & { kind: "member" | "team" };

// A comment's box: what's written, with @ opening a list of the workspace's members and teams below it, narrowed as
// you type their name. The box keeps focus as it would in any combobox: ↑ and ↓ move through the list, Enter or Tab
// puts the one chosen in as a mention, and Escape closes the list (a second Escape, or Cancel, leaves an edit). The
// mention is written as a link the API reads ([@Avery Stone](mention:user_…)). Ctrl or ⌘ and Enter sends it, as the
// button does, with an Idempotency-Key kept for its retries.
export function Composer({
  label,
  people,
  initial = "",
  submit,
  submitLabel,
  pendingLabel,
  failedTitle,
  onDone,
  onCancel,
  focusOnOpen = false,
}: {
  /** what the box is, for a screen reader, and what its placeholder says */
  label: string;
  people: readonly Mentionable[];
  initial?: string;
  submit: (form: FormData) => Promise<ActionResult>;
  submitLabel: string;
  pendingLabel: string;
  failedTitle: string;
  onDone?: () => void;
  onCancel?: () => void;
  /**
   * focus the box as it appears, its caret at the end: only for a box someone opened by pressing Reply or Edit, as a
   * dialog's first field takes it; never one on the page as it loads
   */
  focusOnOpen?: boolean;
}) {
  const id = useId();
  const listId = `${id}-mentions`;
  const [stamp, renew] = useIdempotencyKey();
  const [text, setText] = useState(initial);
  const [caret, setCaret] = useState(initial.length);
  const [dismissed, setDismissed] = useState<number | null>(null);
  const [active, setActive] = useState(0);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const box = useRef<HTMLTextAreaElement>(null);
  useEffect(() => {
    if (focusOnOpen && box.current) {
      const end = box.current.value.length;
      box.current.focus();
      box.current.setSelectionRange(end, end);
    }
  }, [focusOnOpen]);

  const mention = activeMention(text, caret);
  const choices = mention && mention.start !== dismissed ? matchPeople(people, mention.query) : [];
  const listing = mention !== undefined && mention.start !== dismissed && choices.length > 0;
  const current = listing ? Math.min(active, choices.length - 1) : -1;
  const failed = result && !result.ok ? result : undefined;
  const error = errorFor(failed?.errors, "body");

  function track(el: HTMLTextAreaElement) {
    setText(el.value);
    setCaret(el.selectionStart ?? el.value.length);
  }

  function choose(person: Mentionable) {
    if (!mention) return;
    const next = insertMention(text, mention.start, caret, person);
    setText(next.text);
    setCaret(next.caret);
    setActive(0);
    requestAnimationFrame(() => {
      box.current?.focus();
      box.current?.setSelectionRange(next.caret, next.caret);
    });
  }

  function startMention() {
    const el = box.current;
    const at = el?.selectionStart ?? text.length;
    const before = text.slice(0, at);
    const insert = before === "" || /\s$/.test(before) ? "@" : " @";
    const next = before + insert + text.slice(at);
    setText(next);
    setCaret(at + insert.length);
    setDismissed(null);
    setActive(0);
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(at + insert.length, at + insert.length);
    });
  }

  async function send(form: HTMLFormElement) {
    if (pending) return;
    const data = new FormData(form);
    stamp(data);
    setPending(true);
    const res = await submit(data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setText("");
      setCaret(0);
      onDone?.();
    } else {
      box.current?.focus();
    }
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (listing) {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        const step = event.key === "ArrowDown" ? 1 : -1;
        setActive((current + step + choices.length) % choices.length);
        return;
      }
      if (event.key === "Enter" || event.key === "Tab") {
        event.preventDefault();
        choose(choices[current]);
        return;
      }
      if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        setDismissed(mention.start);
        return;
      }
    }
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      if (event.currentTarget.form) void send(event.currentTarget.form);
      return;
    }
    if (event.key === "Escape" && onCancel) {
      event.preventDefault();
      onCancel();
    }
  }

  return (
    <form
      onSubmit={(event: FormEvent<HTMLFormElement>) => {
        event.preventDefault();
        void send(event.currentTarget);
      }}
      className="flex flex-col gap-2"
    >
      <FailedAlert
        title={failedTitle}
        message={failed && formMessage(failed, ["body"])}
        requestId={failed?.requestId}
      />
      <div className="relative">
        <Textarea
          ref={box}
          id={`${id}-body`}
          name="body"
          aria-label={label}
          placeholder={`${label}. Type @ to mention someone.`}
          value={text}
          maxLength={MAX_COMMENT}
          rows={3}
          aria-autocomplete="list"
          aria-controls={listing ? listId : undefined}
          aria-activedescendant={listing ? `${listId}-${current}` : undefined}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          onChange={(e) => {
            track(e.currentTarget);
            setActive(0);
          }}
          onSelect={(e) => track(e.currentTarget)}
          onKeyDown={onKeyDown}
          onBlur={() => setDismissed(mention?.start ?? null)}
          onFocus={() => setDismissed(null)}
        />
        {listing && (
          <div
            id={listId}
            role="listbox"
            aria-label="People to mention"
            className="absolute inset-x-0 top-full z-20 mt-1 max-h-60 overflow-y-auto rounded-md border bg-popover p-1 text-sm text-popover-foreground shadow-md"
          >
            {choices.map((p, i) => (
              <div
                key={p.id}
                id={`${listId}-${i}`}
                role="option"
                aria-selected={i === current}
                tabIndex={-1}
                className="flex cursor-default items-center justify-between gap-2 rounded-sm px-2 py-1.5 aria-selected:bg-muted"
                onMouseDown={(e) => {
                  // Keep focus in the box: the list is part of it.
                  e.preventDefault();
                  choose(p);
                }}
              >
                <span className="min-w-0 truncate">{p.name}</span>
                <span className="text-xs text-muted-foreground">{p.kind === "team" ? "Team" : "Member"}</span>
              </div>
            ))}
          </div>
        )}
        <span aria-live="polite" className="sr-only">
          {listing ? `${choices.length} to mention. Up and down to choose, Enter to mention.` : ""}
        </span>
      </div>
      <FieldError id={`${id}-error`}>{error}</FieldError>
      <div className="flex flex-wrap items-center gap-2">
        <Button type="submit" size="sm" disabled={pending}>
          {pending && <Spinner data-icon="inline-start" />}
          {pending ? pendingLabel : submitLabel}
        </Button>
        {onCancel && (
          <Button type="button" variant="ghost" size="sm" onClick={onCancel} disabled={pending}>
            Cancel
          </Button>
        )}
        <Button type="button" variant="ghost" size="sm" onClick={startMention} disabled={people.length === 0}>
          <AtSignIcon aria-hidden data-icon="inline-start" />
          Mention
        </Button>
        <span className="ms-auto hidden text-xs text-muted-foreground sm:inline">
          <Kbd>Ctrl</Kbd> <Kbd>Enter</Kbd> to send
        </span>
      </div>
    </form>
  );
}
