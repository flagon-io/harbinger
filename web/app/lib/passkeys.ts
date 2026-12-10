// Passkeys and security keys, as the app words them. Kept free of Next.js so node --test runs it as it is.

/** The most keys one person may have, as the API allows. */
export const MAX_PASSKEYS = 20;

/** The longest name a key may have. */
export const PASSKEY_NAME_MAX_LENGTH = 64;

/** What kind of key it is, as the list says: a passkey syncs between devices, a security key lives on one. */
export function passkeyKind(kind: "passkey" | "security_key"): string {
  return kind === "passkey" ? "Passkey" : "Security key";
}

/**
 * A name to start from for a key made on this device, from its browser's user agent: "Passkey on Mac", or just
 * "Passkey" for a device it can't tell. The person can change it before it's added, and at any time after.
 */
export function defaultPasskeyName(userAgent: string): string {
  const devices: [RegExp, string][] = [
    [/iPhone/, "iPhone"],
    [/iPad/, "iPad"],
    [/Android/, "Android"],
    [/Macintosh|Mac OS X/, "Mac"],
    [/Windows/, "Windows"],
    [/CrOS/, "Chromebook"],
    [/Linux/, "Linux"],
  ];
  const device = devices.find(([pattern]) => pattern.test(userAgent));
  return device ? `Passkey on ${device[1]}` : "Passkey";
}
