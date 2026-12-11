import type { Metadata } from "next";
import Link from "next/link";
import { notFound, redirect } from "next/navigation";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { AssistantChat } from "@/app/[workspace]/_assistant/assistant-chat";
import { aiPolicy, currentUser, toSignIn, workspaceBySlug } from "@/lib/api";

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
    <div className="flex flex-1 flex-col items-center px-4 pt-6 pb-8 sm:px-6 md:pt-12">
      <div className="flex w-full max-w-xl flex-col gap-6">
        <div className="flex flex-col gap-2 text-center">
          <p className="text-xs font-semibold tracking-widest text-brand uppercase">{workspace.name} is ready</p>
          <h1 className="font-semibold tracking-tight text-2xl">What will you use Harbinger for?</h1>
          <p className="text-sm text-balance text-muted-foreground">
            {interview
              ? "Tell Ask about your business, and it suggests what to start with. Or skip this: you can make a plan later."
              : "A few questions, and we'll suggest what to start with. Every one is optional, and so is this step."}
          </p>
        </div>
        <div className="rounded-xl border p-5 sm:p-8">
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
        </div>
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
      </div>
    </div>
  );
}
