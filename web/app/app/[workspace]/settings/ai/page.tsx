import type { Metadata } from "next";

import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";

import { aiPolicy, aiUsageMonth, workspaceBySlug } from "@/lib/api";
import { choiceLabel, type ModelPolicy } from "@/lib/assistant";

import { AssistantSwitch } from "../../_assistant/assistant-switch";
import { MembersOnly } from "../../members-only";
import { AIHeader, assistantSection, modelSection } from "./ai-header";
import { ModelChoiceForm } from "./model-choice-form";
import { Usage } from "./usage";

export const metadata: Metadata = { title: "AI" };

// The workspace's AI (docs/engineering/assistant.md): whether its members have Ask, and the model its metered AI work
// runs on. Its owners change both; every other member sees what they are. Its owners and admins also see what its AI
// used and cost this month, billable apart from included. Where the installation has no model provider, the page says
// so, and there's nothing to change.
export default function AIPage({ params }: PageProps<"/[workspace]/settings/ai">) {
  const slug = params.then((p) => p.workspace);
  return (
    <MembersOnly slug={slug}>
      <AI slug={slug} />
    </MembersOnly>
  );
}

async function AI({ slug }: { slug: Promise<string> }) {
  const workspace = await workspaceBySlug(await slug);
  if (!workspace.ok) {
    return null;
  }
  const { id, role } = workspace.data;
  const owner = role === "owner";
  const [policy, usage] = await Promise.all([aiPolicy(id), owner || role === "admin" ? aiUsageMonth(id) : null]);
  if (!policy.ok) {
    return null;
  }
  const { assistant_enabled: enabled, provider_configured: configured, model } = policy.data;
  if (!configured || !model) {
    return (
      <>
        <AIHeader />
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No AI to set up</EmptyTitle>
            <EmptyDescription>
              This installation has no model provider, so there&apos;s no AI to set up: new workspaces answer their
              setup questions as a form.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      </>
    );
  }
  return (
    <>
      <AIHeader />
      <div className="flex flex-col gap-10">
        <SettingsSection
          {...assistantSection}
          description={
            owner
              ? "Ask helps everyone in the workspace get set up, and answers questions about Harbinger. Turned off, nothing of the workspace is sent to a model provider."
              : `Ask is ${enabled ? "on" : "off"} for everyone in the workspace. Only its owners turn it on or off.`
          }
        >
          {owner && (
            <div className="flex items-center gap-3">
              <AssistantSwitch workspaceId={id} enabled={enabled} />
              <span aria-hidden="true" className="text-sm">
                Ask for everyone in the workspace
              </span>
            </div>
          )}
        </SettingsSection>
        <SettingsSection {...modelSection}>
          <Models model={model} />
          {owner ? (
            <ModelChoiceForm workspaceId={id} policy={model} />
          ) : (
            <p className="text-sm text-muted-foreground">Chosen: {choiceLabel(model)}. Only its owners change it.</p>
          )}
        </SettingsSection>
        {usage?.ok && <Usage month={usage.data} />}
      </div>
    </>
  );
}

/** The models the workspace runs on now: the setup interview's, and Ask's and its metered work's. */
function Models({ model }: { model: ModelPolicy }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
      <dt className="text-muted-foreground">Setup interview</dt>
      <dd>{model.setup.name}, the same for every workspace, and not billed</dd>
      <dt className="text-muted-foreground">Ask and metered AI work</dt>
      <dd>
        {model.effective.name}
        {model.effective.status === "deprecated" &&
          `, retiring${model.effective.retires_on ? ` on ${model.effective.retires_on}` : ""}`}
      </dd>
    </dl>
  );
}
