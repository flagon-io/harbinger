import { loadEnvironment, siteUrls } from "@harbinger/config";

/** This environment's addresses for www, the API and the docs. */
export function urls() {
  return siteUrls(loadEnvironment(process.env));
}
