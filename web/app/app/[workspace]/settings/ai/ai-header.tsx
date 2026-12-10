import { SettingsHeader } from "@/app/(account)/settings/_settings/settings-header";

// The AI page's title and what it's for, written once for the page and its loading state.
export function AIHeader() {
  return (
    <SettingsHeader title="AI">
      <p>
        Ask, the assistant, and the models the workspace&apos;s AI runs on. Setup and help always run on the
        installation&apos;s setup model, free to the workspace; everything else is metered, on the model chosen here.
      </p>
    </SettingsHeader>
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
    "What the workspace's metered AI work runs on. A role follows the installation as it updates its models; a model stays that model until it retires.",
} as const;
