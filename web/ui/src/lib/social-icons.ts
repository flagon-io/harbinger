// The logos SocialIcon draws: other companies', from simple-icons. Kept free of React, so a site's tests can check
// what it links to against them.
import { type SimpleIcon, siBluesky, siDiscord, siGithub, siX, siYoutube } from "simple-icons";

/**
 * The networks there's a logo for, each simple-icons' drawing, imported by name so only these are shipped. A network
 * goes here when a site first links to it.
 */
export const socialIcons = {
  bluesky: siBluesky,
  discord: siDiscord,
  github: siGithub,
  x: siX,
  youtube: siYoutube,
} as const satisfies Record<string, SimpleIcon>;

export type SocialNetwork = keyof typeof socialIcons;

/** Whether there's a logo for a network. */
export function hasSocialIcon(network: string): network is SocialNetwork {
  return Object.hasOwn(socialIcons, network);
}

/**
 * A network's own color, for its logo's hover, as a CSS color: undefined when it's too dark to see on a dark page
 * (near black, as some are), so the link keeps the text's color instead.
 */
export function brandColor(network: SocialNetwork): string | undefined {
  const { hex } = socialIcons[network];
  const channel = (offset: number) => {
    const value = parseInt(hex.slice(offset, offset + 2), 16) / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  const luminance = 0.2126 * channel(0) + 0.7152 * channel(2) + 0.0722 * channel(4);
  return luminance < 0.05 ? undefined : `#${hex}`;
}
