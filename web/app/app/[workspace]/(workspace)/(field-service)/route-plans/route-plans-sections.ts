// The route plans' pages' words, for the pages and their loading states alike.

export const routePlansLine =
  "A day's visits ordered into each technician's route, from the depot and back: plan to preview it, then apply it to give each visit its technician and time.";

export const planSection = {
  id: "plan-the-day",
  title: "Plan the day",
  description:
    "For a territory, its technicians and depot, or for the technicians you choose. Planning previews: nothing changes until you apply it.",
};

export const inForceSection = {
  id: "in-force",
  title: "In force",
  description: "The plan applied last for the day: the routes its visits were given.",
};

export const dayPlansSection = {
  id: "day-plans",
  title: "The day's plans",
  description: "Every plan made for the day, the newest first, previews and applied alike.",
};

export const planFactsSection = {
  id: "plan-facts",
  title: "What was planned",
  description: "Who it plans for, their hours, how travel was measured, and when it was made and applied.",
};

export const routesSection = {
  id: "routes",
  title: "Routes",
  description: "Each technician's stops in order, with when they arrive, and their day in all.",
};

export const unassignedSection = {
  id: "unassigned",
  title: "Not placed",
  description: "The visits no route could take, and why.",
};

export const skippedSection = {
  id: "skipped",
  title: "Left as they were",
  description:
    "The visits applying it didn't change, and why: changed since it was made, locked or started meanwhile, or gone.",
};

export const offSection = {
  id: "off",
  title: "Not on the road",
  description: "Who was asked for but isn't working this day, and why.",
};

export const planMapSection = {
  id: "plan-map",
  title: "Map",
  description:
    "Each route from where its day starts (the depot, D, or a home, H) through its stops, numbered in order, and back, in its own color.",
};
