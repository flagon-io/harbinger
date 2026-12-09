import { mark, markColors } from "@harbinger/ui/lib/brand";

// The mark's two color pairs: its tile is the foreground and its letter the background, so it inverts with the theme,
// as LogoMark does. brandIcon uses the light pair, since it can't know what a home screen puts behind it.
export default function BrandIconThemes() {
  return (
    <div className="flex gap-6">
      {(["light", "dark"] as const).map((theme) => (
        <div
          key={theme}
          className={`flex flex-col items-center gap-2 rounded-xl p-4 ${theme === "dark" ? "bg-neutral-950" : "bg-white"}`}
        >
          <svg width={64} height={64} viewBox={mark.viewBox} aria-hidden>
            <rect {...mark.tile} fill={markColors[theme].tile} />
            <path d={mark.letter} fill={markColors[theme].letter} />
          </svg>
          <span className={`font-mono text-xs ${theme === "dark" ? "text-neutral-400" : "text-neutral-500"}`}>
            {theme}
          </span>
        </div>
      ))}
    </div>
  );
}
