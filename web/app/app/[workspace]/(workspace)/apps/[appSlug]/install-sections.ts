// An install screen's sections' words, written once for the screen and its loading state.

export const installSections = {
  adds: { title: "What it adds", description: "What the workspace gets once it's installed." },
  meanwhile: {
    title: "Meanwhile",
    description: "The integrations that do its job until it's finished, connected in the workspace's settings.",
  },
  needs: {
    title: "What it needs",
    description: "The apps it builds on: those installed with it, and those every workspace has already.",
  },
  scopes: {
    title: "What it may do",
    description: "What it asks of the workspace, each with why, in its words, beside what it allows.",
  },
  install: { title: "Install", description: "Installing is for the workspace's owners and admins." },
} as const;
