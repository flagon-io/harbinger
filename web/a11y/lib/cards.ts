// Reading a page's link card: the Open Graph and Twitter tags in its HTML, and the size of the PNG they name. Kept
// dependency-free, so node --test runs it as it is.

/** The content of every <meta> whose property or name is key, in the page's order. */
export function metaContents(html: string, key: string): string[] {
  const out: string[] = [];
  for (const [tag] of html.matchAll(/<meta\b[^>]*>/g)) {
    const named = new RegExp(`\\b(?:property|name)="${key.replace(/[.:]/g, "\\$&")}"`).test(tag);
    const content = tag.match(/\bcontent="([^"]*)"/);
    if (named && content) out.push(content[1].replaceAll("&amp;", "&"));
  }
  return out;
}

/** A PNG's width and height, from its header, or null if the bytes aren't a PNG. */
export function pngSize(bytes: Uint8Array): { width: number; height: number } | null {
  const signature = [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a];
  if (bytes.length < 24 || signature.some((b, i) => bytes[i] !== b)) return null;
  const view = new DataView(bytes.buffer, bytes.byteOffset, bytes.byteLength);
  if (String.fromCharCode(...bytes.subarray(12, 16)) !== "IHDR") return null;
  return { width: view.getUint32(16), height: view.getUint32(20) };
}
