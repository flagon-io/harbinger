import { type SocialLogo, viewBoxOf } from "@harbinger/ui/lib/social-icons";

type SocialIconProps = {
  /** Which logo: one of lib/social-icons' socialIcons, such as socialIcons.discord, or siDiscord on its own. */
  logo: SocialLogo;
  /** Its width and height: a CSS length, or pixels. */
  size?: string | number;
  className?: string;
};

/**
 * Another company's logo, from simple-icons or the company's own file (lib/social-icons), drawn inline in the text's
 * color (currentColor), so it takes its color from the link around it: muted at rest, the company's own on hover
 * (brandColor). It's decorative, hidden from a screen reader: the link it sits in carries the name ("Harbinger on
 * Discord"). It takes the logo itself, not a network's name, so a page ships only the logos it draws.
 */
export function SocialIcon({ logo, size = "1.25rem", className }: SocialIconProps) {
  return (
    <svg
      viewBox={viewBoxOf(logo)}
      width={size}
      height={size}
      fill="currentColor"
      aria-hidden="true"
      focusable="false"
      className={className}
    >
      <path d={logo.path} />
    </svg>
  );
}
