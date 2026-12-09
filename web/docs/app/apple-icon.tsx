import { brandIcon } from "@harbinger/ui/components/brand-icon";

// The home screen's icon on iOS, which reads no SVG: the mark at 180 pixels, Apple's size for Retina iPhones, square,
// since iOS rounds the corners itself.
export const size = { width: 180, height: 180 };
export const contentType = "image/png";

export default function AppleIcon() {
  return brandIcon(size.width, "square");
}
