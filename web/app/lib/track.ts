import { headers } from "next/headers";
import { after } from "next/server";

import { analyticsSettings, globalPrivacyControl } from "@harbinger/config/analytics";
import { serverAnalytics, type ServerProperties } from "@harbinger/config/analytics-server";

import { currentUser } from "@/lib/api";

/**
 * The product's events, each sent from the server action where it happens, once its response is sent (after): signed
 * up, signed in, made a workspace, joined one. Each is the signed-in person's, by their user ID (theirs from the
 * session, or the one given, when the session is only now set), never their name or address; a workspace is named by
 * its ID, as a property. Nothing happens when analytics are off, or when the request carries Global Privacy Control
 * (Sec-GPC: 1): not even the lookup of who's signed in.
 */
export async function track(event: ProductEvent, properties: ServerProperties, userId?: string): Promise<void> {
  if (!analyticsSettings(process.env) || globalPrivacyControl(await headers())) {
    return;
  }
  let id = userId;
  if (!id) {
    try {
      id = (await currentUser())?.id;
    } catch {
      // The API couldn't say who's signed in: the event goes without them, rather than the action failing.
    }
  }
  after(() => serverAnalytics.capture(event, id, properties));
}

/** The events we name: few, each a step someone takes. */
export type ProductEvent = "signed_up" | "signed_in" | "workspace_created" | "invitation_accepted";
