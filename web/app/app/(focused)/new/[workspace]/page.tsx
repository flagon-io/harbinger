import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { AssistantChat } from "@/app/[workspace]/_assistant/assistant-chat";
import { aiPolicy, currentUser, toSignIn, workspaceBySlug } from "@/lib/api";

import { FocusedCard } from "../../focused-card";
import { SetupForm } from "./setup-form";

export const metadata: Metadata = { title: "What will you use Harbinger for?" };

// The step after making a workspace, and the only optional one (docs/engineering/assistant.md#onboarding): what will
// you use Harbinger for? Its owners and admins answer it; anyone else is taken to the workspace. With the assistant,
// it's an interview (AssistantChat, for onboarding), and the form is a link away; without it, it's the form. Either
// recommends from the official catalog, picks nothing, and offers starting from the core as an equal choice. It's
// skipped by leaving: the workspace is ready either way, and the overview offers the plan later.
export default async function Onboarding({ params, searchParams }: PageProps<"/new/[workspace]">) {
  const { workspace: slug } = await params;
  if (!(await currentUser())) {
    return toSignIn(`/new/${slug}`);
  }
  const res = await workspaceBySlug(slug);
  if (!res.ok) {
    notFound();
  }
  const workspace = res.data;
  if (workspace.role === "member") {
    redirect(`/${workspace.slug}`);
  }
  const policy = await aiPolicy(workspace.id);
  const interview = policy.ok && policy.data.assistant_available && (await searchParams).form === undefined;
  return (
    <FocusedCard
      title="What will you use Harbinger for?"
      description={
        interview
          ? `${workspace.name} is ready. Tell Ask about your business, and it suggests what to start with. Or skip this: you can make a plan later.`
          : `${workspace.name} is ready. A few questions, and we'll suggest what to start with. Every one is optional, and so is this step.`
      }
      footer={
        <div className="flex flex-wrap items-center justify-center gap-2">
          {interview && (
            <Link href={`/new/${workspace.slug}?form`} className={buttonVariants({ variant: "ghost", size: "sm" })}>
              Answer as a form instead
            </Link>
          )}
          <Link href={`/${workspace.slug}`} className={buttonVariants({ variant: "ghost", size: "sm" })}>
            Skip for now
          </Link>
        </div>
      }
    >
      {interview ? (
        <AssistantChat
          slug={workspace.slug}
          workspaceId={workspace.id}
          role={workspace.role}
          purpose="onboarding"
          className="h-112"
        />
      ) : (
        <SetupForm slug={workspace.slug} />
      )}
    </FocusedCard>
  );
}
