import { PageHeader } from "@harbinger/ui/components/page-header";

// The workflows' pages' words, known before the API answers: written once, for the pages and their loading states.

export function WorkflowsHeader() {
  return (
    <PageHeader title="Workflows">
      <p>
        When something happens in this workspace, or a date comes, a workflow does what you&apos;ve set: makes a task,
        sends a message, tags a record, calls a URL. Each run is listed here, with how every step went.
      </p>
    </PageHeader>
  );
}

export const workflowsSection = {
  id: "workflows",
  title: "Your workflows",
  description: "Owners and admins make them, pause them and retry their runs. A paused workflow starts nothing.",
} as const;

export const runsSection = {
  id: "workflow-runs",
  title: "Recent runs",
  description: "Newest first, kept for 30 days. A failed step is tried again on its own before the run fails.",
} as const;
