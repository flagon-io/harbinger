import { type Environment, siteUrls } from "@harbinger/config";

/** The docs' footer: home is this environment's www, and the fine print is its pages there, as at the foot of www. */
export function footer(environment: Environment) {
  const { www } = siteUrls(environment);
  return {
    home: www,
    links: [
      { label: "Terms", href: `${www}/terms` },
      { label: "Privacy", href: `${www}/privacy` },
      { label: "Security", href: `${www}/security` },
    ],
  };
}
