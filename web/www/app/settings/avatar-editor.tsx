"use client";

import { ImageUpIcon } from "lucide-react";
import { type ChangeEvent, useEffect, useId, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Label } from "@harbinger/ui/components/ui/label";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { Slider } from "@harbinger/ui/components/ui/slider";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { AccountAvatar } from "@/app/_shell/account-menu";
import type { Account } from "@/lib/account";
import {
  AVATAR_ACCEPT,
  AVATAR_MAX_BYTES,
  AVATAR_MAX_ZOOM,
  AVATAR_SIDE,
  cropSquare,
  unusablePicture,
} from "@/lib/avatars";

import { FailedAlert } from "./_settings/failed-alert";
import { removeAvatar, setAvatar, startAvatarUpload } from "./profile-actions";

type Failure = { message: string; requestId?: string };

const hint = "A PNG, JPEG, WebP or GIF. It's cropped to a square.";

/** The picture while who you are loads: the avatar's circle, its button, and the same hint under it. */
export function AvatarEditorSkeleton() {
  return (
    <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
      <Skeleton className="size-24 rounded-full" />
      <div className="flex flex-col gap-2">
        <Skeleton className="h-8 w-40" />
        <p className="text-sm text-muted-foreground">{hint}</p>
      </div>
    </div>
  );
}

// Your picture: shown large, with a way to upload a new one and to remove it. A new one is cropped to a square in the
// browser (from the middle, zoomed in to frame it), drawn at AVATAR_SIDE pixels as WebP, and uploaded straight to
// where pictures are kept, at the URL the API gives for it; then it's set as your avatar. So what's kept is only ever
// a small square picture, and the original never leaves the browser.
export function AvatarEditor({ account }: { account: Account }) {
  const input = useRef<HTMLInputElement>(null);
  const [source, setSource] = useState<ImageBitmap | null>(null);
  const [zoom, setZoom] = useState(1);
  const [pending, setPending] = useState(false);
  const [failure, setFailure] = useState<Failure>();
  const [pickError, setPickError] = useState<string>();
  const zoomId = useId();

  async function pick(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (!file) {
      return;
    }
    const problem = unusablePicture(file);
    if (problem) {
      setPickError(problem);
      return;
    }
    try {
      setPickError(undefined);
      setFailure(undefined);
      setZoom(1);
      setSource(await createImageBitmap(file));
    } catch {
      setPickError("That picture can't be read. Choose another.");
    }
  }

  function close() {
    source?.close();
    setSource(null);
  }

  async function save() {
    if (!source) {
      return;
    }
    setPending(true);
    setFailure(undefined);
    const done = await upload(source, zoom);
    setPending(false);
    if (done) {
      setFailure(done);
      return;
    }
    close();
    toast.add({ title: "Your new picture is set", type: "success" });
  }

  return (
    <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center">
      <AccountAvatar account={account} className="size-24" large />
      <div className="flex flex-col gap-2">
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" size="sm" onClick={() => input.current?.click()}>
            <ImageUpIcon aria-hidden data-icon="inline-start" />
            {account.avatar_url ? "Change picture" : "Upload a picture"}
          </Button>
          {account.avatar_url && (
            <ConfirmButton
              label="Remove"
              variant="ghost"
              size="sm"
              title="Remove your picture?"
              description="Your initials are shown in its place, wherever people see you."
              confirm="Remove picture"
              destructive
              action={async () => {
                const res = await removeAvatar();
                return res.ok ? undefined : res;
              }}
              onConfirmed={() => toast.add({ title: "Your picture is removed", type: "success" })}
            />
          )}
        </div>
        <p className="text-sm text-muted-foreground" id={`${zoomId}-hint`}>
          {hint}
        </p>
        {pickError && (
          <p role="alert" className="text-sm text-destructive">
            {pickError}
          </p>
        )}
        <input
          ref={input}
          type="file"
          accept={AVATAR_ACCEPT}
          className="sr-only"
          tabIndex={-1}
          aria-hidden
          onChange={pick}
        />
      </div>
      <Dialog open={source !== null} onOpenChange={(open) => !open && !pending && close()}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>Your new picture</DialogTitle>
            <DialogDescription>It&apos;s cropped to a square from the middle. Zoom in to frame it.</DialogDescription>
          </DialogHeader>
          {source && <Preview source={source} zoom={zoom} />}
          <div className="flex flex-col gap-3">
            <Label htmlFor={zoomId}>Zoom</Label>
            <Slider
              id={zoomId}
              min={1}
              max={AVATAR_MAX_ZOOM}
              step={0.01}
              value={zoom}
              onValueChange={(value) => setZoom(Array.isArray(value) ? value[0] : value)}
              aria-label="Zoom"
            />
          </div>
          <FailedAlert title="Your picture wasn't set" message={failure?.message} requestId={failure?.requestId} />
          <DialogFooter>
            <Button variant="outline" onClick={close} disabled={pending}>
              Cancel
            </Button>
            <Button onClick={save} disabled={pending}>
              {pending && <Spinner aria-hidden />}
              Set picture
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

// The square as it will be saved, in the circle it will be shown in.
function Preview({ source, zoom }: { source: ImageBitmap; zoom: number }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  useEffect(() => {
    const ctx = canvas.current?.getContext("2d");
    if (ctx) {
      draw(ctx, source, zoom, 256);
    }
  }, [source, zoom]);
  return (
    <div className="flex justify-center">
      <div role="img" aria-label="Your new picture, as it will be shown">
        <canvas ref={canvas} width={256} height={256} aria-hidden className="size-48 rounded-full border bg-muted" />
      </div>
    </div>
  );
}

function draw(ctx: CanvasRenderingContext2D, source: ImageBitmap, zoom: number, side: number) {
  const { x, y, side: from } = cropSquare(source.width, source.height, zoom);
  ctx.clearRect(0, 0, side, side);
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(source, x, y, from, from, 0, 0, side, side);
}

// The crop, as a file: WebP, or PNG where the browser can't write WebP.
async function crop(source: ImageBitmap, zoom: number): Promise<Blob> {
  const canvas = document.createElement("canvas");
  canvas.width = AVATAR_SIDE;
  canvas.height = AVATAR_SIDE;
  draw(canvas.getContext("2d")!, source, zoom, AVATAR_SIDE);
  const webp = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/webp", 0.9));
  if (webp?.type === "image/webp") {
    return webp;
  }
  return new Promise((resolve, reject) =>
    canvas.toBlob((png) => (png ? resolve(png) : reject(new Error("no picture"))), "image/png"),
  );
}

// Uploads the crop and sets it as your avatar: undefined once it's set, or what went wrong.
async function upload(source: ImageBitmap, zoom: number): Promise<Failure | undefined> {
  const file = await crop(source, zoom);
  if (file.size > AVATAR_MAX_BYTES) {
    return { message: "That picture is too detailed to keep under 1 MB. Try zooming in, or another picture." };
  }
  const started = await startAvatarUpload(file.type, file.size, crypto.randomUUID());
  if (!started.ok) {
    return started;
  }
  const { id, upload_url, upload_headers } = started.upload;
  try {
    const put = await fetch(upload_url, { method: "PUT", headers: upload_headers, body: file });
    if (!put.ok) {
      return { message: "The picture couldn't be uploaded. Try again." };
    }
  } catch {
    return { message: "The picture couldn't be uploaded. Check your connection and try again." };
  }
  const set = await setAvatar(id);
  return set.ok ? undefined : set;
}
