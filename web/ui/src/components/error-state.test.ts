// ErrorState and the error boundaries' page, rendered on the server: one h1, support's reference and a way to try
// again, and the error itself only where APP_ENV is local.
import assert from "node:assert/strict";
import { test } from "node:test";

import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";

import "../testing/tsx.ts";

const { ErrorBoundaryPage, ErrorEnvironment, ErrorState, errorDetails } = await import("./error-state.tsx");

const count = (html: string, re: RegExp) => html.match(re)?.length ?? 0;

const serverError = Object.assign(new Error("database password rejected for harbinger_app"), { digest: "2481936502" });

const boundary = (appEnv: string | undefined) =>
  renderToStaticMarkup(
    createElement(ErrorEnvironment, {
      appEnv,
      children: createElement(ErrorBoundaryPage, { error: serverError, retry: () => undefined }),
    }),
  );

test("an error page gives the error's ID and a way to try again, never the message, outside local", () => {
  for (const appEnv of ["production", "staging", "test", undefined, "Local", ""]) {
    const html = boundary(appEnv);
    assert.match(html, /Error ID: <code[^>]*>2481936502<\/code>/, String(appEnv));
    assert.match(html, />Try again<\/button>/);
    assert.equal(count(html, /<h1\b/g), 1);
    assert.doesNotMatch(html, /password|harbinger_app|<details|at /, String(appEnv));
  }
});

test("with APP_ENV=local, an error page shows the message and the stack too", () => {
  const html = boundary("local");
  assert.match(html, /Error ID: <code[^>]*>2481936502<\/code>/);
  assert.match(html, /<details open/);
  assert.match(html, /database password rejected for harbinger_app/);
  assert.match(html, /<pre[^>]*>Error: database password rejected/);
});

test("without an environment said, as in global-error, an error page shows only the reference", () => {
  const html = renderToStaticMarkup(createElement(ErrorBoundaryPage, { error: serverError, retry: () => undefined }));
  assert.match(html, /Error ID: <code[^>]*>2481936502<\/code>/);
  assert.doesNotMatch(html, /password|<details/);
});

test("errorDetails is nothing anywhere but local, and reads what was thrown when it isn't an Error", () => {
  assert.equal(errorDetails(serverError, "production"), undefined);
  assert.equal(errorDetails(serverError, undefined), undefined);
  assert.deepEqual(errorDetails("plain", "local"), { message: "plain" });
});

test("an error page in a frame is no landmark; on its own it's the page's main", () => {
  assert.match(renderToStaticMarkup(createElement(ErrorState)), /^<main id="content"/);
  assert.doesNotMatch(renderToStaticMarkup(createElement(ErrorState, { landmark: false })), /<main|id="content"/);
});

test("its way home goes where it's told, in its words, or is left out", () => {
  const html = renderToStaticMarkup(createElement(ErrorState, { home: "/acme", homeLabel: "Workspace home" }));
  assert.match(html, /<a href="\/acme"[^>]*>Workspace home<\/a>/);
  assert.doesNotMatch(renderToStaticMarkup(createElement(ErrorState, { home: null })), /<a /);
});

test("a Server Action the server doesn't have says Harbinger was updated, and reloads rather than retries", async () => {
  // What Next.js throws in the browser when a page from before a deploy calls an action the new build doesn't have.
  const { UnrecognizedActionError } = await import("next/dist/client/components/unrecognized-action-error.js");
  const html = renderToStaticMarkup(
    createElement(ErrorEnvironment, {
      appEnv: "local",
      children: createElement(ErrorBoundaryPage, {
        error: new UnrecognizedActionError('Server Action "60ef" was not found on the server.'),
        retry: () => undefined,
      }),
    }),
  );
  assert.match(html, /<h1[^>]*>Harbinger was just updated<\/h1>/);
  assert.match(html, /Reload it, then try again\./);
  assert.match(html, />Reload<\/button>/);
  assert.doesNotMatch(html, /Something went wrong|Try again<\/button>|Error ID|<details/);
});

test("any other error keeps the usual page, even one that names a Server Action", () => {
  const html = renderToStaticMarkup(
    createElement(ErrorBoundaryPage, { error: new Error("Server Action failed"), retry: () => undefined }),
  );
  assert.match(html, /Something went wrong/);
  assert.match(html, />Try again<\/button>/);
});
