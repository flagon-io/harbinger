import { PageHeader } from "@harbinger/ui/components/page-header";

// The AI page's title and what it's for, written once for the page and its loading state.
export function AIHeader() {
  return (
    <PageHeader title="AI">
      <p>
        Ask, the assistant, and the models the workspace&apos;s AI runs on. The setup interview runs on the
        installation&apos;s setup model, free to the workspace. Ask&apos;s conversations run on the model chosen here,
        each keeping the one it started on, and what they do in the workspace is metered.
      </p>
    </PageHeader>
  );
}

/** The section turning the assistant on or off. */
export const assistantSection = {
  id: "assistant",
  title: "Ask, the assistant",
} as const;

/** The section choosing the model. */
export const modelSection = {
  id: "model",
  title: "Model",
  description:
    "What Ask's conversations and the workspace's metered AI work run on. A new conversation starts on it and keeps it. A role follows the installation as it updates its models; a model stays that model until it retires.",
} as const;
