import Link from "next/link";
import type { Metadata } from "next";

import { privacyEmail } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";

import { textLink } from "../../marketing";
import { LegalList, LegalPage, LegalSection } from "../legal-page";

export const metadata: Metadata = publicPage(pages.privacy);

/** Who processes data for us, and what each does: the companies Harbinger Cloud runs on. */
const processors: readonly { name: string; does: string }[] = [
  {
    name: "Fly.io",
    does: "Runs the product, the API and the docs, and the Postgres database where your account and workspaces are kept, in its Ashburn, Virginia region in the United States.",
  },
  {
    name: "Tigris",
    does: "Stores the profile pictures people upload: the object storage Fly.io offers, run by Tigris. A picture is private until it's checked and set as someone's, then anyone with its address can see it.",
  },
  {
    name: "Resend",
    does: "Sends our email: sign-in codes, invitations and notices about your account. It sees the address and the message.",
  },
  {
    name: "PostHog",
    does: "Product analytics and error tracking, in its United States cloud, as the analytics section describes.",
  },
];

export default function PrivacyPolicy() {
  return (
    <LegalPage title="Privacy Policy" updated="2026-12-11">
      <LegalSection id="who-we-are" title="Who we are">
        <p>
          Harbinger is built and run by Flagon, Inc. This policy covers Harbinger Cloud, the product at
          useharbinger.com, and the sites around it: this one and the docs. When it says &ldquo;we&rdquo;, it means
          Flagon, Inc.
        </p>
        <p>
          What you and your team put in a workspace is yours. We keep it to run Harbinger for you, and use it for
          nothing else. If you run Harbinger yourself, you decide what happens to its data, and your installation sends
          nothing to us.
        </p>
      </LegalSection>

      <LegalSection id="what-we-collect" title="What we collect, and why">
        <LegalList>
          <li>
            <strong className="text-foreground">Your account</strong>: your name, your email addresses, and a picture if
            you upload one, so you can sign in and your team can see who you are. A password, if you set one, is kept
            only as a one-way hash we can&apos;t turn back into it. Your notification settings: which of your addresses
            each workspace&apos;s email goes to, and which kinds you&apos;ve turned off.
          </li>
          <li>
            <strong className="text-foreground">Signing in</strong>: your sessions, each kept as a hash of its token,
            with when it started and when it ends; and the personal access tokens you make, each with its name, what it
            may do, a hash and its last four characters.
          </li>
          <li>
            <strong className="text-foreground">Your workspaces</strong>: each one&apos;s name and address, its members
            and their roles, and the invitations sent, with the address each went to and who sent it.
          </li>
          <li>
            <strong className="text-foreground">What you put in a workspace</strong>, to keep it, show it to the people
            you&apos;ve let in, and do what you ask with it.
          </li>
          <li>
            <strong className="text-foreground">Apps you connect</strong>: which app, what you let it do, and in which
            workspaces, so it can act for you and you can take it back.
          </li>
          <li>
            <strong className="text-foreground">The security log</strong>: who did what to your account or a workspace,
            and when, with the request&apos;s ID and a hash of your network address. Never your address itself, a token
            or anything personal. It&apos;s there so you and a workspace&apos;s owners can see what happened.
          </li>
          <li>
            <strong className="text-foreground">Limits on tries</strong>: how many times a network or an email address
            has tried to sign in, counted by a hash of it and kept only while the limit needs it, so nobody can guess
            their way in.
          </li>
          <li>
            <strong className="text-foreground">Request logs</strong>: each request&apos;s method, route, status and how
            long it took, to keep the service running. Never the full address you asked for, or who you are.
          </li>
        </LegalList>
        <p>
          When you set a password, we check it against passwords known from breaches. Only the first five characters of
          its hash leave our servers, which can&apos;t identify the password or you.
        </p>
      </LegalSection>

      <LegalSection id="locations" title="Addresses kept as evidence, and their location">
        <p>
          Some records are evidence of what someone agreed to: a customer accepting a quote, and someone agreeing to
          receive a workspace&apos;s email or texts. Each keeps the IP address it came from and its approximate
          location: the country, region and city that address&apos;s network is in, not where the person was. The
          location is worked out on our own servers, from a location database we keep with the API, never by asking
          anyone else. Both are kept as long as the record they&apos;re evidence for.
        </p>
        <p>
          The location database is{" "}
          <a href="https://db-ip.com" className={textLink}>
            IP Geolocation by DB-IP
          </a>
          , licensed under{" "}
          <a href="https://creativecommons.org/licenses/by/4.0/" className={textLink}>
            Creative Commons Attribution 4.0
          </a>
          .
        </p>
      </LegalSection>

      <LegalSection id="audit-log" title="When the audit log arrives">
        <p>
          Every plan will include an audit log of what happens in a workspace. It isn&apos;t built yet. When it ships,
          each entry will record the IP address the action came from and its approximate location, worked out the same
          way. Both are kept as long as the workspace&apos;s audit history: 90 days on every plan, longer if a workspace
          pays to keep more.
        </p>
      </LegalSection>

      <LegalSection id="cookies" title="Cookies and storage">
        <p>
          We use cookies only for what the site needs: one to keep you signed in, which scripts on the page can&apos;t
          read, and two to remember your choice of light or dark and whether the product&apos;s sidebar is open. Your
          theme is also kept in your browser&apos;s storage. There are no analytics or advertising cookies, so
          there&apos;s nothing to agree to.
        </p>
      </LegalSection>

      <LegalSection id="analytics" title="Analytics and errors">
        <p>
          We use PostHog to count how Harbinger is used and to find what breaks. It&apos;s set up to learn as little
          about you as it can, so there&apos;s no cookie banner to answer:
        </p>
        <LegalList>
          <li>
            Nothing is stored on your device: no cookie, and nothing in your browser&apos;s storage. It runs in memory,
            and forgets you when you leave or reload. On the site and the docs, a visit is one page load, counted and
            never tied to another.
          </li>
          <li>
            If your browser sends Global Privacy Control, nothing you do is measured: PostHog never starts in your
            browser, and our servers send none of the events above for you. An error our servers hit is still reported,
            so we can fix it.
          </li>
          <li>
            Your browser sends to our own domain, which passes events on. It doesn&apos;t pass on your cookies or your
            IP address, and PostHog is set to discard IP data, so analytics never keeps your address or where you are.
          </li>
          <li>
            Only signed-in people are counted as people, by their user ID alone: never a name or an email address.
            Someone who isn&apos;t signed in is never tied to more than one page load.
          </li>
          <li>
            Only the events we choose: pages viewed, signing up and in, making a workspace, accepting an invitation, and
            errors. No recording of your screen or your clicks, no form contents, no heatmaps and no surveys.
          </li>
          <li>
            Every address an event carries is cut to its path and any campaign tags (utm_*). Never the rest, which can
            hold a code or a token.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="what-we-dont-do" title="What we don't do">
        <LegalList>
          <li>We don&apos;t sell your data, and we share it with no one but the processors below, to run Harbinger.</li>
          <li>We don&apos;t show ads, and we don&apos;t track you for advertising, here or on other sites.</li>
          <li>We don&apos;t use cookies for analytics.</li>
        </LegalList>
      </LegalSection>

      <LegalSection id="where" title="Where your data is">
        <p>
          Your account and workspaces are kept in the United States, on Fly.io in Ashburn, Virginia. Profile pictures
          are kept by Tigris, analytics by PostHog in the United States, and email passes through Resend as it&apos;s
          sent. Keeping a workspace&apos;s data in another region isn&apos;t offered yet.
        </p>
      </LegalSection>

      <LegalSection id="processors" title="Who processes it for us">
        <p>These companies process data for us, only to provide what each does:</p>
        <LegalList>
          {processors.map((p) => (
            <li key={p.name}>
              <strong className="text-foreground">{p.name}</strong>: {p.does}
            </li>
          ))}
        </LegalList>
      </LegalSection>

      <LegalSection id="how-long" title="How long we keep it">
        <LegalList>
          <li>A sign-in code works for 10 minutes.</li>
          <li>A session ends after 14 days unused, and 90 days after you signed in at most, or when you sign out.</li>
          <li>An invitation works for seven days after it was last sent.</li>
          <li>A workspace&apos;s old address finds it for its members for 90 days after it changes.</li>
          <li>
            Deleting a workspace removes it, its members and its invitations at once, and purges its data. The security
            log keeps the record that it was deleted, which no one can read any more.
          </li>
          <li>
            Deleting your account removes it, your addresses, sessions, tokens and settings at once, ends every
            app&apos;s access, takes you out of every workspace and deletes those only you were in. The security log
            keeps the record that it was deleted, which no one can read any more.
          </li>
          <li>Your account and your workspaces are kept until you delete them, or ask us to.</li>
        </LegalList>
        <p>
          How long backups, the security log and analytics are kept isn&apos;t settled yet. This page will say when it
          is.
        </p>
      </LegalSection>

      <LegalSection id="your-rights" title="Your rights">
        <LegalList>
          <li>
            <strong className="text-foreground">See and correct it</strong>: your name, picture, email addresses,
            sessions and tokens are in your account&apos;s settings, where you can change them.
          </li>
          <li>
            <strong className="text-foreground">Export it</strong>: export is free on every plan. Your account&apos;s
            settings export everything kept about you as one file. Exporting a workspace yourself isn&apos;t built yet;
            until it is, ask us.
          </li>
          <li>
            <strong className="text-foreground">Delete it</strong>: you can delete your account in its settings, and a
            workspace&apos;s owners can delete it in its settings.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="contact" title="Contact">
        <p>
          Questions about your data, or a request about it: write to{" "}
          <a href={`mailto:${privacyEmail}`} className={textLink}>
            {privacyEmail}
          </a>
          , or find us through the{" "}
          <Link href="/contact" className={textLink}>
            contact page
          </Link>
          .
        </p>
      </LegalSection>
    </LegalPage>
  );
}
