import Link from "next/link";
import type { Metadata } from "next";

import { cta } from "@harbinger/ui/components/cta";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";

import { Checklist, Closer, DocsLink, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { discordUrl, licenseUrl, repoUrl } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";

export const metadata: Metadata = publicPage(pages.openSource);

const repo = [
  {
    label: "cmd/, internal/",
    title: "The API",
    body: "One Go binary: the server, its migrations and its health check, on Postgres.",
  },
  {
    label: "services/",
    title: "Modules and services",
    body: "Every module is a service here, with its own routes, schema and migrations. There's an example to copy.",
  },
  {
    label: "web/app/",
    title: "The app",
    body: "The product you sign up and work in. Next.js and TypeScript.",
  },
  {
    label: "web/www/",
    title: "The site",
    body: "What you're reading: our public site, which your install doesn't need.",
  },
  {
    label: "web/docs/",
    title: "The docs",
    body: "The documentation site, with the API reference rendered from the running server.",
  },
  {
    label: "web/ui/",
    title: "The design system",
    body: "The components, tokens and themes every screen is built from.",
  },
  {
    label: ".docker/, .deploy/",
    title: "How it ships",
    body: "The images, a compose file that runs a whole install on one machine, and the deploy configuration we use ourselves.",
  },
];

export default function OpenSource() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Open source"
        title="Every line, in the open."
        lede="The whole suite, every module and every feature, is open source under the MIT License. Read it, run it on your own servers, change it to fit your business. No edition with the good parts held back."
      >
        <a href={repoUrl} className={cta()}>
          View on GitHub
        </a>
        <DocsLink path="/get-started" className={cta("secondary")}>
          Read the docs
        </DocsLink>
      </PageHero>
      <Section
        id="promise"
        eyebrow="The promise"
        title="MIT, without an asterisk."
        lede="The license is short and it means what it says: use it, copy it, change it, sell what you build with it. Keep the notice."
      >
        <div className="max-w-measure">
          <Checklist
            items={[
              "The code Cloud runs is the code in the repository. There is no private, better version.",
              "Self-hosting has every module and every feature, single sign-on and audit logs included. What Cloud adds is that we run it.",
              "There's no enterprise edition, no separately licensed code and nothing held back for Cloud: what we run is what you get.",
              <>
                The name and the mark are trademarks, so a fork goes by its own name. The{" "}
                <a href={licenseUrl} className={textLink}>
                  license
                </a>{" "}
                covers the code.
              </>,
            ]}
          />
        </div>
      </Section>
      <Section
        id="repository"
        eyebrow="The repository"
        title="What's in it."
        lede="One repository, the whole suite: one Go module and one web workspace."
      >
        <Points items={repo} />
      </Section>
      <Section
        id="self-host"
        eyebrow="Self-host"
        title="Run it yourself."
        lede="An install is three things: the API, Postgres and the app. The docs and a public site are there if you want them. Run it from containers or binaries, on any host, behind any reverse proxy."
      >
        <ol className="flex max-w-measure list-decimal flex-col gap-3 pl-5 marker:text-muted-foreground">
          <li>
            Clone the{" "}
            <a href={repoUrl} className={textLink}>
              repository
            </a>
            .
          </li>
          <li>
            Point it at Postgres and an email server, and give it its addresses. A missing setting stops it, naming what
            it takes.
          </li>
          <li>
            Run the migrations, then the API and the app. The{" "}
            <DocsLink path="/get-started/self-hosting" className={textLink}>
              self-hosting guide
            </DocsLink>{" "}
            has the details, and a compose file to try it on one machine.
          </li>
        </ol>
        <div className="flex max-w-measure flex-col gap-4">
          <h3 className="text-lg font-medium">What you take on</h3>
          <Checklist
            items={[
              "You run and pay for your own infrastructure: the database, the servers, backups, upgrades and security.",
              "You bring your own email provider, and HTTPS in front.",
              <>
                Support comes from the community on{" "}
                <NewTabLink href={discordUrl} className={textLink}>
                  Discord
                </NewTabLink>
                , where the team and other people running Harbinger help when they can, with no guarantees.
              </>,
              <>
                For most teams,{" "}
                <Link href="/pricing" className={textLink}>
                  Cloud&apos;s free allowance
                </Link>{" "}
                is the easier way to start.
              </>,
            ]}
          />
        </div>
      </Section>
      <Section
        id="funding"
        eyebrow="Who pays for it"
        title="Cloud funds the project."
        lede="Harbinger is built by Flagon, Inc. Businesses that would rather not run it themselves pay for Harbinger Cloud, and that pays the people who build every module in the open. Everyone gets the same code."
      >
        <div>
          <Link href="/cloud" className={textLink}>
            About Harbinger Cloud
          </Link>
        </div>
      </Section>
      <Closer
        title="Clone it. Run it. Make it yours."
        body="Everything you need is in the repository, and in the docs."
      >
        <a href={repoUrl} className={cta()}>
          View on GitHub
        </a>
        <DocsLink path="/get-started" className={cta("secondary")}>
          Read the docs
        </DocsLink>
      </Closer>
    </MarketingPage>
  );
}
