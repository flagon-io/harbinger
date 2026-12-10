// Runs in the browser before the page hydrates. Next.js calls onRouterTransitionStart as each client navigation
// begins, which tells the bar along the window's top that a page is changing (@harbinger/ui/lib/navigation-progress).
export { onRouterTransitionStart } from "@harbinger/ui/lib/navigation-progress";
