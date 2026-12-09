import Link from "next/link";
import type { Metadata } from "next";

import { repoUrl, reportVulnerabilityUrl, securityEmail } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";

import { textLink } from "../../marketing";
import { LegalList, LegalPage, LegalSection } from "../legal-page";

export const metadata: Metadata = publicPage(pages.security);

export default function Security() {
  return (
    <LegalPage title="Security" updated="2026-12-09">
      <LegalSection id="report" title="Reporting a vulnerability">
        <p>
          Please don&apos;t post it in public.{" "}
          <a href={reportVulnerabilityUrl} className={textLink}>
            Report it privately on GitHub
          </a>
          , through the repository&apos;s private vulnerability reporting, with what you found and how to see it, and
          we&apos;ll take it from there. Without a GitHub account, write to{" "}
          <a href={`mailto:${securityEmail}`} className={textLink}>
            {securityEmail}
          </a>{" "}
          instead. Security reports are always answered, on every plan. Don&apos;t reach anyone else&apos;s data while
          you look: use accounts and workspaces of your own.
        </p>
        <p>
          This page is also where our{" "}
          <a href="/.well-known/security.txt" className={textLink}>
            security.txt
          </a>{" "}
          points.
        </p>
      </LegalSection>

      <LegalSection id="workspaces-apart" title="Each workspace is kept apart">
        <p>
          Workspaces are kept apart by the database, not by our code remembering to. Every table that belongs to a
          workspace has row-level security turned on and forced, so a query only ever sees the workspace it runs in, and
          an update to the database stops if a table is missing it. Which workspace that is comes only from your
          membership, never from what a request says. Another workspace&apos;s data answers as if it didn&apos;t exist,
          and every test that involves workspaces uses two, to prove neither sees the other.
        </p>
      </LegalSection>

      <LegalSection id="signing-in" title="Signing in">
        <LegalList>
          <li>
            A password is at least 15 characters, or at least 8 with a number and a lowercase letter. A new one is
            checked against passwords known from breaches, sending only the first five characters of its hash, and kept
            only as an Argon2id hash.
          </li>
          <li>
            You can also sign in with a six-digit code by email, good for 10 minutes and 5 tries. You don&apos;t need a
            password at all.
          </li>
          <li>
            Tries are limited, by email address and by network, and the answer is the same whether or not an account
            exists, so nobody can guess their way in or learn who has an account.
          </li>
          <li>
            A session ends after 14 days unused, and 90 days after you signed in at most. Its token is kept only as a
            hash, in a cookie scripts on the page can&apos;t read. You can see every session you have, and end any of
            them, or all but the one you&apos;re using.
          </li>
          <li>
            Changing your password signs you out everywhere else, revokes your tokens, and emails you. Making a token or
            changing your password asks you to have signed in recently.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="tokens-and-apps" title="Tokens and apps">
        <LegalList>
          <li>
            A personal access token does only what you chose when you made it, and expires within a year. It&apos;s
            shown once and kept only as a hash. Its prefix and checksum let secret scanners spot one that leaks.
          </li>
          <li>
            Apps, and AI assistants through our MCP server, connect by OAuth: you see what an app asks for and approve
            it, and we email you when you do. Every app uses PKCE, its access lasts an hour at most, and a refresh token
            works once: if a used one comes back, everything issued from it is revoked, and we tell you.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="security-log" title="The security log">
        <p>
          What happens to your account and your workspaces (apps granted and revoked, members changed, a workspace
          deleted) is recorded in a security log that can only be added to, never changed. Each entry holds who acted,
          what they did, the request&apos;s ID and a hash of their network: never an address, a token or anything
          personal.
        </p>
      </LegalSection>

      <LegalSection id="in-transit" title="In transit and in your browser">
        <LegalList>
          <li>
            Everything is served over HTTPS, and Strict-Transport-Security keeps browsers on it for two years, on every
            subdomain.
          </li>
          <li>
            Each page has a Content-Security-Policy with a nonce made for that response, so only scripts we sent can
            run, and no other site can put Harbinger in a frame.
          </li>
          <li>The product reaches the API over a private network that never leaves our hosting provider&apos;s.</li>
          <li>
            A picture you upload is checked (its size, its type and its first bytes) before anyone else can see it.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="every-plan" title="On every plan">
        <p>
          Security isn&apos;t an upsell. Single sign-on, SAML, two-factor authentication, SCIM, roles, approvals and the
          audit log are part of every plan, by the plans&apos; own terms. Not all of them are built yet: two-factor
          authentication and passkeys come next, and the rest follow. When each arrives, it&apos;s on every plan.
        </p>
      </LegalSection>

      <LegalSection id="open-source" title="Read the code">
        <p>
          Harbinger is open source, so you don&apos;t have to take our word for any of this: every line is in the{" "}
          <a href={repoUrl} className={textLink}>
            repository
          </a>
          , and every change to it is a pull request anyone can read.
        </p>
        <p>
          We don&apos;t hold security certifications or third-party audits yet. When we do, they&apos;ll be listed here.
          Questions about any of this: the{" "}
          <Link href="/contact" className={textLink}>
            contact page
          </Link>{" "}
          says where to ask.
        </p>
      </LegalSection>
    </LegalPage>
  );
}
