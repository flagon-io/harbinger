"use client";

import { CheckIcon, CopyIcon } from "lucide-react";
import { useEffect, useState, type ComponentProps } from "react";

import { Button } from "@harbinger/ui/components/ui/button";

/**
 * Copies `value` to the clipboard: an icon button, named for what it copies ("Copy token"), that shows a check for two
 * seconds once it's done and says so to a screen reader. A clipboard the browser refuses leaves it as it was.
 */
export function CopyButton({
  value,
  label = "Copy",
  variant = "outline",
  size = "icon",
  className,
}: {
  value: string;
  /** the button's name, saying what it copies */
  label?: string;
  variant?: ComponentProps<typeof Button>["variant"];
  size?: ComponentProps<typeof Button>["size"];
  className?: string;
}) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) {
      return;
    }
    const done = setTimeout(() => setCopied(false), 2000);
    return () => clearTimeout(done);
  }, [copied]);
  return (
    <>
      <Button
        type="button"
        variant={variant}
        size={size}
        className={className}
        aria-label={label}
        onClick={() =>
          navigator.clipboard.writeText(value).then(
            () => setCopied(true),
            () => setCopied(false),
          )
        }
      >
        {copied ? <CheckIcon aria-hidden /> : <CopyIcon aria-hidden />}
      </Button>
      <span role="status" className="sr-only">
        {copied ? "Copied" : ""}
      </span>
    </>
  );
}
