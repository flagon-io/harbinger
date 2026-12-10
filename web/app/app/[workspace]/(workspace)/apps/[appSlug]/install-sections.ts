// An install screen's sections' words, written once for the screen and its loading state.

export const installSections = {
  adds: { title: "What it adds", description: "What the workspace gets once it's installed." },
  needs: {
    title: "What it needs",
    description: "The apps it builds on: those installed with it, and those every workspace has already.",
  },
  scopes: {
    title: "What it may do",
    description: "What it asks of the workspace, each with why, in its words, beside what it allows.",
  },
  install: { title: "Install", description: "Installing is for the workspace's owners and admins." },
  included: {
    title: "Included in every workspace",
    description:
      "Every workspace has it, so it's never installed or removed. It stays out of the way until an app uses it.",
  },
} as const;
