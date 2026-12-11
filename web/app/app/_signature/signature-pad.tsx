"use client";

import { EraserIcon } from "lucide-react";
import { type PointerEvent, useEffect, useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";

// A signature, drawn with a finger, a stylus or the mouse on a white card, as on paper: dark ink whatever the theme,
// so the image reads the same wherever it's shown later. Each stroke ends by handing the drawing up as a PNG's data
// URL (what a visit's completion or a quote's acceptance keeps); Clear starts again and hands up nothing. The signer's
// name is typed beside it. Until it's signed, its hint says how to sign, and whether a signature is needed.
export function SignaturePad({
  id,
  labelledBy,
  onChange,
  hint = "Draw with a finger, a stylus or the mouse. Optional.",
  errorId,
}: {
  id: string;
  /** the visible label's id */
  labelledBy: string;
  onChange: (dataUrl: string) => void;
  /** what the hint says before it's signed */
  hint?: string;
  /** the id of what's wrong with it, when something is: said with the hint */
  errorId?: string;
}) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const drawing = useRef(false);
  const [signed, setSigned] = useState(false);

  // The canvas is drawn at the screen's density (at most twice), at the width it's laid out at.
  useEffect(() => {
    const c = canvas.current;
    if (!c) return;
    const ratio = Math.min(window.devicePixelRatio || 1, 2);
    const [width, height] = [c.offsetWidth, c.offsetHeight];
    c.width = Math.round(width * ratio);
    c.height = Math.round(height * ratio);
    const ctx = c.getContext("2d");
    if (!ctx) return;
    ctx.scale(ratio, ratio);
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, width, height);
    ctx.lineWidth = 2.25;
    ctx.lineCap = "round";
    ctx.lineJoin = "round";
    ctx.strokeStyle = "#111827";
  }, []);

  const point = (e: PointerEvent<HTMLCanvasElement>) => {
    // Its laid-out size over its size on screen, which an opening dialog's animation scales.
    const c = e.currentTarget;
    const r = c.getBoundingClientRect();
    return {
      x: ((e.clientX - r.left) * c.offsetWidth) / r.width,
      y: ((e.clientY - r.top) * c.offsetHeight) / r.height,
    };
  };

  function clear() {
    const c = canvas.current;
    const ctx = c?.getContext("2d");
    if (!c || !ctx) return;
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, c.offsetWidth, c.offsetHeight);
    setSigned(false);
    onChange("");
  }

  return (
    <div
      role="group"
      aria-labelledby={labelledBy}
      aria-describedby={errorId ? `${id}-hint ${errorId}` : `${id}-hint`}
      className="flex flex-col gap-2"
    >
      <canvas
        ref={canvas}
        id={id}
        aria-hidden
        className="h-40 w-full cursor-crosshair touch-none rounded-md border bg-white"
        onPointerDown={(e) => {
          const ctx = canvas.current?.getContext("2d");
          if (!ctx) return;
          e.currentTarget.setPointerCapture(e.pointerId);
          drawing.current = true;
          const p = point(e);
          ctx.beginPath();
          ctx.moveTo(p.x, p.y);
          ctx.lineTo(p.x + 0.01, p.y + 0.01);
          ctx.stroke();
        }}
        onPointerMove={(e) => {
          if (!drawing.current) return;
          const ctx = canvas.current?.getContext("2d");
          if (!ctx) return;
          const p = point(e);
          ctx.lineTo(p.x, p.y);
          ctx.stroke();
        }}
        onPointerUp={() => {
          if (!drawing.current) return;
          drawing.current = false;
          setSigned(true);
          onChange(canvas.current?.toDataURL("image/png") ?? "");
        }}
        onPointerCancel={() => {
          drawing.current = false;
        }}
      />
      <div className="flex items-center justify-between gap-2">
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {signed ? "Signed. Clear it to sign again." : hint}
        </p>
        <Button type="button" variant="ghost" size="sm" onClick={clear} disabled={!signed}>
          <EraserIcon aria-hidden data-icon="inline-start" />
          Clear
        </Button>
      </div>
    </div>
  );
}
