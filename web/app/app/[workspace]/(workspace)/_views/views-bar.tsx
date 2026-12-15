"use client";

import { ChevronDownIcon, CopyIcon, EllipsisIcon, PencilIcon, SaveIcon, Trash2Icon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmDialog } from "@harbinger/ui/components/confirm-button";
import { Badge } from "@harbinger/ui/components/ui/badge";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@harbinger/ui/components/ui/dropdown-menu";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import {
  type OwnerKind,
  type View,
  type ViewDefinition,
  type Viewer,
  audienceLabel,
  mayChange,
  sections,
} from "@/lib/views";

import { type ViewResult, copyView, createView, deleteView, updateView } from "./actions";

type Team = { key: string; label: string };

// The views bar: the object's saved views, the person's own, their teams' and the workspace's, to switch between;
// saving what the list shows now into the open view (only if it's still the version they opened: someone else's
// change since says so), or as a new one, theirs or, if they may share views, a team's or the workspace's; copying
// one into their own; renaming and deleting one they may change.
export function ViewsBar({
  workspaceId,
  object,
  views,
  selected,
  viewer,
  teams,
  edited,
  definition,
  onSelect,
  onViews,
}: {
  workspaceId: string;
  object: string;
  views: readonly View[];
  selected?: View;
  viewer: Viewer;
  /** The teams the viewer is in, for sharing a view with one. */
  teams: readonly Team[];
  /** Whether the list shows something other than the open view. */
  edited: boolean;
  /** What the list shows now, as a view's definition. */
  definition: () => ViewDefinition;
  onSelect: (view: View | undefined) => void;
  /** The views after a change, and the one to open. */
  onViews: (views: View[], open: View | undefined) => void;
}) {
  const [saving, setSaving] = useState(false);
  const [dialog, setDialog] = useState<"new" | "copy" | "rename" | "delete">();
  const opener = useRef<HTMLButtonElement>(null);
  const teamNames = Object.fromEntries(teams.map((t) => [t.key, t.label]));
  const changeable = selected ? mayChange(selected, viewer) : false;

  const replaced = (view: View) => views.map((v) => (v.id === view.id ? view : v));

  async function save() {
    if (!selected) {
      return;
    }
    setSaving(true);
    const res = await updateView(workspaceId, selected.id, selected.version, { definition: definition() });
    setSaving(false);
    if (!res.ok) {
      toast.add({ title: `“${selected.name}” wasn't saved`, description: res.message, type: "error" });
      return;
    }
    onViews(replaced(res.view), res.view);
    toast.add({ title: `“${res.view.name}” is saved`, type: "success" });
  }

  return (
    <div className="flex flex-wrap items-center gap-2">
      <DropdownMenu>
        <DropdownMenuTrigger
          ref={opener}
          render={
            <Button
              variant="outline"
              size="sm"
              className="max-w-72"
              aria-label={`View: ${selected?.name ?? "All records"}`}
            />
          }
        >
          <span className="truncate">{selected?.name ?? "All records"}</span>
          <ChevronDownIcon aria-hidden data-icon="inline-end" />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="start" className="w-72">
          <DropdownMenuRadioGroup
            value={selected?.id ?? ""}
            onValueChange={(id: string) => onSelect(views.find((v) => v.id === id))}
          >
            <DropdownMenuRadioItem value="">All records</DropdownMenuRadioItem>
            {sections(views).map((s) => (
              <DropdownMenuGroup key={s.kind}>
                <DropdownMenuSeparator />
                <DropdownMenuLabel>{s.label}</DropdownMenuLabel>
                {s.views.map((v) => (
                  <DropdownMenuRadioItem key={v.id} value={v.id}>
                    <span className="flex min-w-0 flex-col">
                      <span className="truncate">{v.name}</span>
                      {v.owner_kind === "team" && (
                        <span className="truncate text-xs text-muted-foreground">{audienceLabel(v, teamNames)}</span>
                      )}
                    </span>
                  </DropdownMenuRadioItem>
                ))}
              </DropdownMenuGroup>
            ))}
          </DropdownMenuRadioGroup>
        </DropdownMenuContent>
      </DropdownMenu>
      {edited && <Badge variant="outline">Unsaved changes</Badge>}
      {selected && changeable && edited && (
        <Button size="sm" onClick={save} disabled={saving}>
          {saving ? <Spinner aria-hidden /> : <SaveIcon aria-hidden data-icon="inline-start" />}
          Save
        </Button>
      )}
      {(edited || !selected) && (
        <Button size="sm" variant={selected && changeable ? "ghost" : "outline"} onClick={() => setDialog("new")}>
          Save as new view
        </Button>
      )}
      {selected && (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<Button variant="ghost" size="icon-sm" aria-label={`More for ${selected.name}`} />}
          >
            <EllipsisIcon aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => setDialog("copy")}>
              <CopyIcon aria-hidden />
              Copy to your views
            </DropdownMenuItem>
            {changeable && (
              <>
                <DropdownMenuItem onClick={() => setDialog("rename")}>
                  <PencilIcon aria-hidden />
                  Rename
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <DropdownMenuItem variant="destructive" onClick={() => setDialog("delete")}>
                  <Trash2Icon aria-hidden />
                  Delete
                </DropdownMenuItem>
              </>
            )}
          </DropdownMenuContent>
        </DropdownMenu>
      )}
      {selected && !changeable && (
        <span className="text-sm text-muted-foreground">{audienceLabel(selected, teamNames)}</span>
      )}
      <NameDialog
        key={dialog}
        open={dialog === "new" || dialog === "copy" || dialog === "rename"}
        onOpenChange={(open) => !open && setDialog(undefined)}
        title={dialog === "copy" ? "Copy to your views" : dialog === "rename" ? "Rename view" : "Save as new view"}
        description={
          dialog === "copy"
            ? "A view of your own, as this one is now: yours to change without changing it."
            : dialog === "rename"
              ? "Everyone who sees it sees the new name."
              : "What the list shows now: its filter, sort, columns and layout. It runs as whoever opens it, so each person sees only what they may."
        }
        initial={dialog === "new" ? "" : dialog === "copy" ? `${selected?.name ?? ""} (copy)` : (selected?.name ?? "")}
        confirm={dialog === "copy" ? "Copy view" : dialog === "rename" ? "Rename" : "Save view"}
        owners={dialog === "new" ? { shares: viewer.shares, teams } : undefined}
        run={async (name, owner, key) => {
          let res: ViewResult;
          if (dialog === "copy" && selected) {
            res = await copyView(workspaceId, selected.id, name, key);
          } else if (dialog === "rename" && selected) {
            res = await updateView(workspaceId, selected.id, selected.version, { name });
          } else {
            res = await createView(workspaceId, object, name, owner, definition(), key);
          }
          if (res.ok) {
            onViews(dialog === "rename" ? replaced(res.view) : [...views, res.view], res.view);
            toast.add({ title: `“${res.view.name}” is saved`, type: "success" });
          }
          return res;
        }}
      />
      {selected && (
        <ConfirmDialog
          open={dialog === "delete"}
          onOpenChange={(open) => !open && setDialog(undefined)}
          title={`Delete “${selected.name}”?`}
          description={
            selected.owner_kind === "member"
              ? "It's gone from your views."
              : `It's gone for ${selected.owner_kind === "workspace" ? "everyone in the workspace" : "everyone in its team"}.`
          }
          confirm="Delete view"
          action={async () => {
            const res = await deleteView(workspaceId, selected.id);
            return res.ok ? undefined : res;
          }}
          onConfirmed={() => {
            onViews(
              views.filter((v) => v.id !== selected.id),
              undefined,
            );
            toast.add({ title: `“${selected.name}” is deleted`, type: "success" });
          }}
        />
      )}
    </div>
  );
}

/** A view's name and, for a new one, who sees it: only you, a team you're in, or everyone (with views:share). */
function NameDialog({
  open,
  onOpenChange,
  title,
  description,
  initial,
  confirm,
  owners,
  run,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  description: string;
  initial: string;
  confirm: string;
  owners?: { shares: boolean; teams: readonly Team[] };
  run: (name: string, owner: { kind: OwnerKind; teamId?: string }, key: string) => Promise<ViewResult>;
}) {
  const [name, setName] = useState(initial);
  const [kind, setKind] = useState<OwnerKind>("member");
  const [teamId, setTeamId] = useState(owners?.teams[0]?.key ?? "");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ViewResult & { ok: false }>();
  // One key for this dialog's sends, so a retry after a lost answer is the same view, never a second.
  const [key] = useState(() => crypto.randomUUID());

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await run(name, { kind, teamId: kind === "team" ? teamId : undefined }, key);
    setPending(false);
    if (res.ok) {
      onOpenChange(false);
    } else {
      setFailed(res);
    }
  }

  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent className="sm:max-w-md">
        <form onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>{title}</DialogTitle>
            <DialogDescription>{description}</DialogDescription>
          </DialogHeader>
          <FailedAlert title="The view wasn't saved" message={failed?.message} requestId={failed?.requestId} />
          <div className="flex flex-col gap-2">
            <Label htmlFor="view-name">Name</Label>
            <Input
              id="view-name"
              required
              maxLength={100}
              autoComplete="off"
              value={name}
              onChange={(e) => setName(e.target.value)}
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its only field
              autoFocus
            />
          </div>
          {owners?.shares && (
            <fieldset className="flex flex-col gap-2">
              <legend className="mb-2 text-sm font-medium">Who sees it</legend>
              <RadioGroup value={kind} onValueChange={(v: string) => setKind(v as OwnerKind)}>
                <Label className="font-normal">
                  <RadioGroupItem value="member" />
                  Only you
                </Label>
                {owners.teams.length > 0 && (
                  <Label className="font-normal">
                    <RadioGroupItem value="team" />A team you&apos;re in
                  </Label>
                )}
                <Label className="font-normal">
                  <RadioGroupItem value="workspace" />
                  Everyone in the workspace
                </Label>
              </RadioGroup>
              {kind === "team" && (
                <NativeSelect aria-label="Team" value={teamId} onChange={(e) => setTeamId(e.target.value)}>
                  {owners.teams.map((t) => (
                    <NativeSelectOption key={t.key} value={t.key}>
                      {t.label}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </fieldset>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={pending}>
              Cancel
            </Button>
            <Button type="submit" disabled={pending}>
              {pending && <Spinner aria-hidden />}
              {confirm}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
