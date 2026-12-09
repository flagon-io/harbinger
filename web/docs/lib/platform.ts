/** Whether a platform's name (navigator.userAgentData's, or navigator.platform) is Apple's, whose shortcuts use ⌘. */
export function isApple(platform: string): boolean {
  return /mac|iphone|ipad|ipod/i.test(platform);
}
