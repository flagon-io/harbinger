import { Button } from "@harbinger/ui/components/ui/button";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { SoonBadge } from "@/app/_shell/soon-badge";

// Signing in with another provider's account: shown now, so the pages have their final shape, and disabled until
// each is wired, saying so with Soon, as the app does. Each on its own line at the form's full width, on every page
// and at every width.
export function SocialButtons() {
  return (
    <div className="flex flex-col gap-3">
      <Button type="button" variant="outline" className={`w-full ${tapHeight}`} disabled>
        <GoogleIcon />
        Continue with Google
        <Soon />
      </Button>
      <Button type="button" variant="outline" className={`w-full ${tapHeight}`} disabled>
        <AppleIcon />
        Continue with Apple
        <Soon />
      </Button>
    </div>
  );
}

// Soon, and "coming soon" for a screen reader, which reads the disabled button by its words.
function Soon() {
  return (
    <>
      <SoonBadge />
      <span className="sr-only">, coming soon</span>
    </>
  );
}

function GoogleIcon() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true">
      <path
        fill="#4285F4"
        d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.27-4.74 3.27-8.1Z"
      />
      <path
        fill="#34A853"
        d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84A11 11 0 0 0 12 23Z"
      />
      <path
        fill="#FBBC05"
        d="M5.84 14.1A6.6 6.6 0 0 1 5.5 12c0-.73.13-1.44.34-2.1V7.06H2.18A11 11 0 0 0 1 12c0 1.78.43 3.45 1.18 4.94l3.66-2.84Z"
      />
      <path
        fill="#EA4335"
        d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15A10.96 10.96 0 0 0 12 1 11 11 0 0 0 2.18 7.06l3.66 2.84C6.71 7.3 9.14 5.38 12 5.38Z"
      />
    </svg>
  );
}

function AppleIcon() {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">
      <path d="M16.37 1.43c0 1.14-.42 2.2-1.24 3.06-.84.88-1.86 1.4-2.96 1.31a3.1 3.1 0 0 1-.02-.38c0-1.1.48-2.27 1.33-3.13.43-.44.97-.8 1.62-1.09.65-.28 1.27-.44 1.85-.47.02.23.02.47.02.7Zm4.3 15.78c-.4.93-.88 1.78-1.43 2.56-.75 1.06-1.37 1.8-1.84 2.2-.74.68-1.53 1.02-2.38 1.04-.6 0-1.33-.17-2.18-.52-.86-.35-1.64-.52-2.36-.52-.76 0-1.57.17-2.44.52-.87.35-1.57.53-2.1.55-.82.04-1.63-.32-2.44-1.07-.51-.45-1.15-1.21-1.92-2.3A15.9 15.9 0 0 1 .57 15.5 13.3 13.3 0 0 1 0 11.53c0-1.47.32-2.74.95-3.8a5.6 5.6 0 0 1 2-2.02 5.36 5.36 0 0 1 2.7-.76c.64 0 1.48.2 2.53.59 1.04.39 1.71.59 2 .59.22 0 .97-.23 2.24-.7 1.2-.43 2.22-.61 3.05-.54 2.25.18 3.94 1.07 5.06 2.67-2.01 1.22-3 2.93-2.99 5.12.02 1.71.64 3.13 1.86 4.26.55.52 1.17.93 1.85 1.21-.15.43-.3.84-.47 1.24Z" />
    </svg>
  );
}
