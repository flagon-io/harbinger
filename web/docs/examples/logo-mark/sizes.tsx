import { LogoMark } from "@harbinger/ui/components/logo-mark";

// Its size is a class: the tile, the letter and the corners scale together.
export default function LogoMarkSizes() {
  return (
    <div className="flex items-end gap-4">
      <LogoMark className="size-6 rounded-md text-base" />
      <LogoMark className="size-8 rounded-lg text-xl" />
      <LogoMark />
      <LogoMark className="size-16 rounded-2xl text-4xl" />
    </div>
  );
}
