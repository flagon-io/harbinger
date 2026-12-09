import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { loadEnvironment, robotsRules } from "@harbinger/config";

import { ownUrl } from "@/lib/site";

// robots.txt, by the environment this server runs in (robotsRules in @harbinger/config): read as it's served, never at
// build time, since one image runs in every environment.
export default async function robots(): Promise<MetadataRoute.Robots> {
  await connection();
  const environment = loadEnvironment(process.env);
  return robotsRules(environment, ownUrl());
}
