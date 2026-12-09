import type { SocialLogo } from "./social-icons.ts";

/**
 * LinkedIn's [in] logo, which simple-icons doesn't carry (taken out at LinkedIn's request). Drawn from LinkedIn's own
 * kit (brand.linkedin.com/downloads, in-logo.zip): the black bug's shape in 24 units, without the registered mark, and
 * its blue as LinkedIn's file has it. LinkedIn allows the bug only in its blue, black or white, never recolored, so
 * it's drawn in the text's full color, never muted (ownColorsOnly).
 */
export const linkedinLogo = {
  title: "LinkedIn",
  hex: "2867B2",
  path: "M1.748 0H22.252A1.748 1.748 0 0 1 24 1.748V22.252A1.748 1.748 0 0 1 22.252 24H1.748A1.748 1.748 0 0 1 0 22.252V1.748A1.748 1.748 0 0 1 1.748 0ZM3.28 5.367A2.058 2.058 0 1 0 7.396 5.367A2.058 2.058 0 1 0 3.28 5.367ZM3.56 8.999V20.44H7.111V8.999ZM9.353 8.999V20.44H12.898V14.564C12.898 13.583 13.088 11.836 14.994 11.836C16.269 11.836 16.896 12.523 16.896 14.578V20.44H20.433V14.504C20.433 12.549 20.553 8.716 16.297 8.716C14.61 8.716 13.357 9.465 12.759 10.683V8.999Z",
  ownColorsOnly: true,
} as const satisfies SocialLogo;
