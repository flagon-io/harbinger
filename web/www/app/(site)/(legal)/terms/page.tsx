import Link from "next/link";
import type { Metadata } from "next";

import { legalEmail, licenseUrl, trademarksUrl } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";
import { defaultSpendCapUsd, freeMemberCap, monthlyMinimumUsd } from "@/lib/pricing";

import { textLink } from "../../marketing";
import { LegalList, LegalPage, LegalSection } from "../legal-page";

export const metadata: Metadata = publicPage(pages.terms);

export default function TermsOfService() {
  return (
    <LegalPage title="Terms of Service" updated="2026-12-09">
      <LegalSection id="these-terms" title="These terms">
        <p>
          These are the terms between you and Flagon, Inc. for using Harbinger Cloud, the service at useharbinger.com.
          By making an account, you agree to them. If you use Harbinger for a business, you agree for it, and confirm
          you may.
        </p>
      </LegalSection>

      <LegalSection id="accounts" title="Your account">
        <LegalList>
          <li>An account is for one person. Give your real name and an email address you can receive mail at.</li>
          <li>
            Keep your password, your sessions and your tokens to yourself. What&apos;s done with them is done as you.
          </li>
          <li>
            Tell us if you think someone else has got into your account. You can end every other session yourself, in
            your account&apos;s settings.
          </li>
        </LegalList>
      </LegalSection>

      <LegalSection id="workspaces" title="Workspaces">
        <p>
          Everything in Harbinger happens in a workspace. Whoever makes one owns it, and can invite people, give them a
          role (owner, admin or member), and remove them. A workspace&apos;s owners decide what goes in it and who sees
          it, and they agree to these terms for it. You can belong to as many workspaces as you&apos;re invited to, and
          leave any of them.
        </p>
      </LegalSection>

      <LegalSection id="plans" title="Plans and paying">
        <p>
          Two plans, with every feature on both. They differ only in capacity and care. The{" "}
          <Link href="/pricing" className={textLink}>
            pricing page
          </Link>{" "}
          has the allowances and the rates.
        </p>
        <LegalList>
          <li>
            <strong className="text-foreground">Free</strong>: the free allowance each month as a ceiling, for up to{" "}
            {freeMemberCap} members, pending invitations included. No card, and nothing is ever billed. At the ceiling,
            metered usage pauses until the month turns over; nothing is deleted. A person can own one Free workspace.
          </li>
          <li>
            <strong className="text-foreground">Pay as you go</strong>: the same allowance, then usage past it at the
            printed rates.{" "}
            {`A month costs $${monthlyMinimumUsd} or your usage, whichever is more, never both: the $${monthlyMinimumUsd} is all usage credit.`}{" "}
            {`Every new workspace on it starts with a $${defaultSpendCapUsd} spend cap, which its owners can change, but never below $${monthlyMinimumUsd}.`}
          </li>
        </LegalList>
        <p>And on every plan, we promise:</p>
        <LegalList>
          <li>Nothing is deleted at the Free ceiling: reading, editing and export keep working.</li>
          <li>We email you at 80% and 100% of the allowance or your cap.</li>
          <li>Export is always free.</li>
          <li>Moving to Free, or leaving, is self-serve, any time.</li>
          <li>Moving to Free removes no one.</li>
          <li>Limits are published, and changes to them come with notice.</li>
          <li>Account and security email is always free.</li>
        </LegalList>
        <p>Billing isn&apos;t built yet. No one is charged before it is, or before these terms are final.</p>
      </LegalSection>

      <LegalSection id="acceptable-use" title="Using it fairly">
        <p>Don&apos;t use Harbinger to:</p>
        <LegalList>
          <li>break the law, or help anyone else break it;</li>
          <li>send spam, through invitations, notifications or anything else;</li>
          <li>upload malware, or anything that would harm the people who open it;</li>
          <li>get into an account, a workspace or data that isn&apos;t yours;</li>
          <li>get around the limits, or put a load on the service meant to harm it.</li>
        </LegalList>
        <p>
          Found a security problem? Report it as the{" "}
          <Link href="/security" className={textLink}>
            security page
          </Link>{" "}
          says, and don&apos;t touch anyone else&apos;s data while you look.
        </p>
      </LegalSection>

      <LegalSection id="your-content" title="Your content stays yours">
        <p>
          What you put in Harbinger belongs to you, or to the workspace it&apos;s in. You let us keep it, copy it and
          process it only as running Harbinger for you needs. We claim nothing else to it.
        </p>
        <p>
          An app you connect, or a token you make, acts as you, with what you let it do. You can take it back at any
          time.
        </p>
      </LegalSection>

      <LegalSection id="open-source" title="The open-source code">
        <p>
          Harbinger&apos;s code is open source under the{" "}
          <a href={licenseUrl} className={textLink}>
            MIT License
          </a>
          , which is separate from these terms. These terms cover the service we run. If you run the code yourself, the
          license applies, and these terms don&apos;t. The name and the mark have{" "}
          <a href={trademarksUrl} className={textLink}>
            rules of their own
          </a>
          .
        </p>
      </LegalSection>

      <LegalSection id="availability" title="Availability">
        <p>
          We work to keep Harbinger running, and to tell you when it isn&apos;t. No plan comes with an uptime guarantee
          today: there&apos;s no service-level agreement, and no credits for downtime. Support is community support on
          Discord on Free, and email on pay as you go, with a reply within one business day.
        </p>
      </LegalSection>

      <LegalSection id="ending" title="Leaving, and ending">
        <p>
          You can leave whenever you like. A workspace&apos;s owners can delete it in its settings, which can&apos;t be
          undone. Export what you want to keep first.
        </p>
        <p>
          We may suspend or close an account or a workspace that breaks these terms. Unless the law or someone&apos;s
          safety stops us, we&apos;ll tell you why first, and give you a chance to export your data.
        </p>
      </LegalSection>

      <LegalSection id="liability" title="Warranty and liability">
        <p>
          We provide Harbinger as it is. We don&apos;t promise it will never fail, lose nothing or suit every purpose.
          As far as the law allows, we&apos;re not liable for indirect losses, such as lost profits or lost business,
          and what we owe you for anything else is limited to what you paid us in the twelve months before it happened.
        </p>
      </LegalSection>

      <LegalSection id="changes" title="Changes to these terms">
        <p>
          When these terms change, this page changes, with its date. For a change that matters, we&apos;ll tell
          workspaces&apos; owners before it takes effect. Using Harbinger after then means you accept the new terms.
        </p>
      </LegalSection>

      <LegalSection id="contact" title="Contact">
        <p>
          Questions about these terms: write to{" "}
          <a href={`mailto:${legalEmail}`} className={textLink}>
            {legalEmail}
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
