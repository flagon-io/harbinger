"use client";

import { useEffect } from "react";

import { lastWorkspaceCookie } from "@/lib/last-workspace";

// Notes the workspace at slug as the one you were last in, as its pages are shown, so your settings can take you back
// to it (lib/last-workspace.ts).
export function useRememberWorkspace(slug: string) {
  useEffect(() => {
    document.cookie = lastWorkspaceCookie(slug, location.protocol === "https:");
  }, [slug]);
}
