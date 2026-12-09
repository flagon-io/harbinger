// The logos SocialIcon draws: other companies', from simple-icons, or our own copy of a company's official file where
// simple-icons has none. Kept free of React, so a site's tests can check what it links to against them.
import {
  siBluesky,
  siDiscord,
  siFacebook,
  siGithub,
  siInstagram,
  siMastodon,
  siReddit,
  siThreads,
  siTiktok,
  siTwitch,
  siX,
  siYoutube,
} from "simple-icons";

import { linkedinLogo } from "./linkedin-logo.ts";

// Each logo on its own too, for a page that shows one in the browser, such as the docs' example, so it ships that one
// rather than every logo in socialIcons.
export {
  linkedinLogo,
  siBluesky,
  siDiscord,
  siFacebook,
  siGithub,
  siInstagram,
  siMastodon,
  siReddit,
  siThreads,
  siTiktok,
  siTwitch,
  siX,
  siYoutube,
};

/**
 * A company's logo, in one color: simple-icons' shape (its title, color and path), with the drawing's viewBox when it
 * isn't simple-icons' 24 units. A network simple-icons doesn't cover gets a file of its own beside this one, in this
 * shape, its path and viewBox copied from the company's official single-color logo, never redrawn.
 */
export type SocialLogo = {
  /** The company's name for it. */
  title: string;
  /** Its color, as six hex digits, without the #. */
  hex: string;
  /** The drawing, one path filled in the text's color. */
  path: string;
  /** The drawing's viewBox: 0 0 24 24, simple-icons', unless it says otherwise. */
  viewBox?: string;
  /**
   * The company allows its logo only in its own colors (its color, black or white): drawn in the text's full color,
   * never muted.
   */
  ownColorsOnly?: boolean;
};

/**
 * The networks there's a logo for, each imported by name, so only these are shipped. A network goes here when a site
 * first links to it, or shows where it will be.
 */
export const socialIcons = {
  bluesky: siBluesky,
  discord: siDiscord,
  facebook: siFacebook,
  github: siGithub,
  instagram: siInstagram,
  linkedin: linkedinLogo,
  mastodon: siMastodon,
  reddit: siReddit,
  threads: siThreads,
  tiktok: siTiktok,
  twitch: siTwitch,
  x: siX,
  youtube: siYoutube,
} as const satisfies Record<string, SocialLogo>;

export type SocialNetwork = keyof typeof socialIcons;

/** Whether there's a logo for a network. */
export function hasSocialIcon(network: string): network is SocialNetwork {
  return Object.hasOwn(socialIcons, network);
}

/** The viewBox a logo is drawn in. */
export function viewBoxOf(logo: SocialLogo): string {
  return logo.viewBox ?? "0 0 24 24";
}

/**
 * A logo's own color, for its hover, as a CSS color: undefined when it's too dark to see on a dark page (near black,
 * as some are), so the link keeps the text's color instead.
 */
export function brandColor({ hex }: SocialLogo): string | undefined {
  const channel = (offset: number) => {
    const value = parseInt(hex.slice(offset, offset + 2), 16) / 255;
    return value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  const luminance = 0.2126 * channel(0) + 0.7152 * channel(2) + 0.0722 * channel(4);
  return luminance < 0.05 ? undefined : `#${hex}`;
}
