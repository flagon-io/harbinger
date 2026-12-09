import { LogoMark } from "@harbinger/ui/components/logo-mark";

// Its size is its height. Under 24 pixels it draws the hinted version, made for a 16-pixel grid. They wrap where a
// phone has no room for all six.
export default function LogoMarkSizes() {
  return (
    <div className="flex flex-wrap items-end gap-6">
      {[16, 20, 24, 32, 48, 96].map((size) => (
        <LogoMark key={size} size={size} />
      ))}
    </div>
  );
}
