// Passkeys and security keys in the browser (WebAuthn), for every web app that asks for one: the app adds them in
// account settings, and the operators' console signs in and confirms each action with them. The API sends a
// ceremony's options in their JSON form (base64url for every binary value) and takes the key's answer back in the same
// form, so neither side handles ArrayBuffers in JSON.
//
// A browser that can do it itself (PublicKeyCredential.parseCreationOptionsFromJSON, parseRequestOptionsFromJSON and
// toJSON) does; one without them gets the same conversion done here. Free of Next.js and the DOM's globals but where
// a ceremony runs, so node --test runs the conversions as they are.

/** A ceremony's options, or a key's answer, as JSON: what the API sends and takes. */
export type WebAuthnJSON = Record<string, unknown>;

/** base64url, without padding, as WebAuthn's JSON forms write binary values. */
export function bytesToBase64url(bytes: ArrayBuffer | ArrayBufferView): string {
  const view =
    bytes instanceof ArrayBuffer
      ? new Uint8Array(bytes)
      : new Uint8Array(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  let binary = "";
  for (const byte of view) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

/** The bytes a base64url string (padded or not) stands for; an error for anything that isn't one. */
export function base64urlToBytes(value: string): Uint8Array<ArrayBuffer> {
  if (!/^[A-Za-z0-9_-]*={0,2}$/.test(value)) {
    throw new TypeError("not base64url");
  }
  const base64 = value.replace(/-/g, "+").replace(/_/g, "/").replace(/=+$/, "");
  const binary = atob(base64 + "=".repeat((4 - (base64.length % 4)) % 4));
  const out = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    out[i] = binary.charCodeAt(i);
  }
  return out;
}

type Descriptor = { id: string; type: string; transports?: string[] };

function descriptors(list: unknown): PublicKeyCredentialDescriptor[] | undefined {
  if (!Array.isArray(list)) {
    return undefined;
  }
  return (list as Descriptor[]).map((d) => ({
    ...d,
    id: base64urlToBytes(d.id),
    type: "public-key",
    transports: d.transports as AuthenticatorTransport[] | undefined,
  }));
}

/**
 * What navigator.credentials.create() takes as publicKey, from the options' JSON form: the challenge, the person's
 * handle and the keys to exclude as bytes, everything else as it is.
 */
export function creationOptions(json: WebAuthnJSON): PublicKeyCredentialCreationOptions {
  const user = json.user as { id: string; name: string; displayName: string };
  const out = {
    ...json,
    challenge: base64urlToBytes(json.challenge as string),
    user: { ...user, id: base64urlToBytes(user.id) },
  } as unknown as PublicKeyCredentialCreationOptions;
  const exclude = descriptors(json.excludeCredentials);
  if (exclude) {
    out.excludeCredentials = exclude;
  }
  return out;
}

/** What navigator.credentials.get() takes as publicKey, from the options' JSON form, as creationOptions does. */
export function requestOptions(json: WebAuthnJSON): PublicKeyCredentialRequestOptions {
  const out = {
    ...json,
    challenge: base64urlToBytes(json.challenge as string),
  } as unknown as PublicKeyCredentialRequestOptions;
  const allow = descriptors(json.allowCredentials);
  if (allow) {
    out.allowCredentials = allow;
  }
  return out;
}

/** The shape of a key's answer this reads: a PublicKeyCredential, or anything that looks like one. */
type Answer = {
  id: string;
  rawId: ArrayBuffer;
  type: string;
  authenticatorAttachment?: string | null;
  response: {
    clientDataJSON: ArrayBuffer;
    attestationObject?: ArrayBuffer;
    authenticatorData?: ArrayBuffer;
    signature?: ArrayBuffer;
    userHandle?: ArrayBuffer | null;
    getTransports?: () => string[];
  };
  getClientExtensionResults?: () => unknown;
  toJSON?: () => unknown;
};

/**
 * A key's answer in its JSON form (RegistrationResponseJSON or AuthenticationResponseJSON), what the API takes: the
 * browser's own toJSON where it has one, else every binary value as base64url.
 */
export function credentialJSON(credential: Answer): WebAuthnJSON {
  if (typeof credential.toJSON === "function") {
    return credential.toJSON() as WebAuthnJSON;
  }
  const r = credential.response;
  const response: WebAuthnJSON = { clientDataJSON: bytesToBase64url(r.clientDataJSON) };
  if (r.attestationObject) {
    response.attestationObject = bytesToBase64url(r.attestationObject);
    response.transports = typeof r.getTransports === "function" ? r.getTransports() : [];
  }
  if (r.authenticatorData) {
    response.authenticatorData = bytesToBase64url(r.authenticatorData);
  }
  if (r.signature) {
    response.signature = bytesToBase64url(r.signature);
  }
  if (r.userHandle) {
    response.userHandle = bytesToBase64url(r.userHandle);
  }
  return {
    id: credential.id,
    rawId: bytesToBase64url(credential.rawId),
    type: credential.type,
    authenticatorAttachment: credential.authenticatorAttachment ?? undefined,
    clientExtensionResults:
      typeof credential.getClientExtensionResults === "function" ? credential.getClientExtensionResults() : {},
    response,
  };
}

/** Whether this browser can use a passkey at all. */
export function passkeysSupported(): boolean {
  return typeof window !== "undefined" && typeof window.PublicKeyCredential === "function" && !!navigator.credentials;
}

type ParsingCredential = typeof PublicKeyCredential & {
  parseCreationOptionsFromJSON?: (json: unknown) => PublicKeyCredentialCreationOptions;
  parseRequestOptionsFromJSON?: (json: unknown) => PublicKeyCredentialRequestOptions;
};

/**
 * Makes a key from the API's creation options (navigator.credentials.create()) and answers its JSON form, for the API
 * to add. Throws what the browser throws: passkeyError says it for a person.
 */
export async function createPasskey(options: WebAuthnJSON): Promise<WebAuthnJSON> {
  const parse = (PublicKeyCredential as ParsingCredential).parseCreationOptionsFromJSON;
  const publicKey = typeof parse === "function" ? parse(options) : creationOptions(options);
  const credential = await navigator.credentials.create({ publicKey });
  if (!credential) {
    throw new DOMException("No key was made.", "NotAllowedError");
  }
  return credentialJSON(credential as unknown as Answer);
}

/**
 * Signs the API's challenge with a key (navigator.credentials.get()) and answers its JSON form: a sign-in, or a
 * confirmation of one action. Throws what the browser throws, as createPasskey.
 */
export async function getPasskey(options: WebAuthnJSON, signal?: AbortSignal): Promise<WebAuthnJSON> {
  const parse = (PublicKeyCredential as ParsingCredential).parseRequestOptionsFromJSON;
  const publicKey = typeof parse === "function" ? parse(options) : requestOptions(options);
  const credential = await navigator.credentials.get({ publicKey, signal });
  if (!credential) {
    throw new DOMException("No key answered.", "NotAllowedError");
  }
  return credentialJSON(credential as unknown as Answer);
}

/** What went wrong with a ceremony, for a person to read: the browser's errors say little themselves. */
export function passkeyError(error: unknown): string {
  const name = error instanceof Error || error instanceof DOMException ? error.name : "";
  switch (name) {
    case "NotAllowedError":
      return "The passkey wasn't used: it was cancelled, or took too long. Try again.";
    case "InvalidStateError":
      return "That device already has a passkey for your account.";
    case "AbortError":
      return "The passkey request was cancelled.";
    case "SecurityError":
      return "This page can't use passkeys: its address isn't one they're made for.";
    case "NotSupportedError":
      return "This browser or device can't make a passkey Harbinger accepts.";
    default:
      return "The passkey didn't work. Try again, or try another device.";
  }
}
