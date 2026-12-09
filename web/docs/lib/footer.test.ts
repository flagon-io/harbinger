import assert from "node:assert/strict";
import { test } from "node:test";

import { footer } from "./footer.ts";

const cloud = {
  APP_ENV: "production",
  SITE_PUBLIC_URL: "https://useharbinger.com",
  APP_PUBLIC_URL: "https://app.useharbinger.com",
  API_PUBLIC_URL: "https://api.useharbinger.com",
  MCP_PUBLIC_URL: "https://mcp.useharbinger.com",
  DOCS_PUBLIC_URL: "https://docs.useharbinger.com",
  TERMS_OF_SERVICE_URL: "https://useharbinger.com/terms",
  PRIVACY_POLICY_URL: "https://useharbinger.com/privacy",
  SECURITY_POLICY_URL: "https://useharbinger.com/security",
};

test("the footer leads to the install's site, and its fine print to the install's policies", () => {
  assert.deepEqual(footer(cloud), {
    home: "https://useharbinger.com",
    links: [
      { label: "Terms", href: "https://useharbinger.com/terms" },
      { label: "Privacy", href: "https://useharbinger.com/privacy" },
      { label: "Security", href: "https://useharbinger.com/security" },
    ],
  });
  assert.equal(footer({ APP_ENV: "local" }).home, "http://localhost:3000");
});

test("without a site, the footer leads to the app, and a policy the install has none of is left out", () => {
  const selfHosted = {
    ...cloud,
    SITE_PUBLIC_URL: "none",
    APP_PUBLIC_URL: "https://harbinger.example.com",
    TERMS_OF_SERVICE_URL: "https://example.com/legal/terms",
    PRIVACY_POLICY_URL: "none",
    SECURITY_POLICY_URL: "none",
  };
  assert.deepEqual(footer(selfHosted), {
    home: "https://harbinger.example.com",
    links: [{ label: "Terms", href: "https://example.com/legal/terms" }],
  });
});
