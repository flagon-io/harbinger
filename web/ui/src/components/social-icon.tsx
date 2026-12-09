import { type SocialNetwork, socialIcons } from "@harbinger/ui/lib/social-icons";

type SocialIconProps = {
  network: SocialNetwork;
  /** Its width and height: a CSS length, or pixels. */
  size?: string | number;
  className?: string;
};

/**
 * Another company's logo, from simple-icons (lib/social-icons), drawn inline in the text's color (currentColor), so it
 * takes its color from the link around it: muted at rest, the company's own on hover (brandColor). It's decorative,
 * hidden from a screen reader: the link it sits in carries the name ("Harbinger on Discord").
 */
export function SocialIcon({ network, size = "1.25rem", className }: SocialIconProps) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      <path d={socialIcons[network].path} />
    </svg>
  );
}
