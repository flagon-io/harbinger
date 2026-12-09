// Reading a page's history from git, for scripts/page-history.mjs: its commits, newest first, and who each author is on
// GitHub. Node's own modules only, so the script runs it with node alone. lib/page-history.ts reads what it wrote.
import { execFileSync } from "node:child_process";

import { gitConfig } from "./shared.ts";

/** A commit to a page's file. */
export interface Change {
  sha: string;
  /** when it was committed, ISO 8601 */
  date: string;
  /** its author's name, as git has it */
  author: string;
  /** its author's GitHub username, when GitHub knows who they are */
  login?: string;
  /** its subject line */
  subject: string;
}

/** A change as git's log has it, with the author's email to find their GitHub account by. */
export type LoggedChange = Omit<Change, "login"> & { email: string };

export const FIELD = "\x1f";

/** git log's --format for parseLog: one commit a line, its fields apart. */
export const LOG_FORMAT = ["%H", "%cI", "%aN", "%aE", "%s"].join("%x1f");

/** git log's output in LOG_FORMAT, newest first, as changes; a line it can't read is left out. */
export function parseLog(log: string): LoggedChange[] {
  return log
    .split("\n")
    .map((line) => line.split(FIELD))
    .filter(([sha, date]) => /^[0-9a-f]{40,64}$/.test(sha ?? "") && !!date)
    .map(([sha, date, author = "", email = "", subject = ""]) => ({ sha, date, author, email, subject }));
}

/** A GitHub username's shape: letters, digits and single hyphens, or an app's, ending [bot]. */
const LOGIN = /^[A-Za-z0-9](?:[A-Za-z0-9]|-(?=[A-Za-z0-9])){0,38}(\[bot\])?$/;

/** Whether text is a GitHub username, so nothing else ever ends up in a profile's address. */
export function isLogin(text: string): boolean {
  return LOGIN.test(text);
}

/**
 * The GitHub username in a GitHub-provided address (12345+octocat@users.noreply.github.com, or the older
 * octocat@users.noreply.github.com), which says who the author is without asking anyone.
 */
export function loginFromEmail(email: string): string | undefined {
  const match = /^(?:\d+\+)?([^@+]+)@users\.noreply\.github\.com$/i.exec(email.trim());
  return match && isLogin(match[1]) ? match[1] : undefined;
}

/**
 * Who an author is on GitHub: from their address when GitHub gave it them, or else by asking GitHub who made one of
 * their commits, through its CLI, signed in or given GH_TOKEN (CI's own token: no secret of ours). Asked once an
 * author, and nobody where the CLI isn't there, can't sign in or GitHub doesn't know them: the page shows the name
 * alone. An author's email is only how they're found: it never leaves here.
 */
export function loginFinder(ask: (sha: string) => string = askGitHub): (change: LoggedChange) => string | undefined {
  const known = new Map<string, string | undefined>();
  return ({ email, sha }) => {
    const key = email.toLowerCase();
    if (!known.has(key)) {
      let login = loginFromEmail(email);
      if (!login) {
        try {
          const answer = ask(sha).trim();
          login = isLogin(answer) ? answer : undefined;
        } catch {
          login = undefined;
        }
      }
      known.set(key, login);
    }
    return known.get(key);
  };
}

function askGitHub(sha: string): string {
  const { user, repo } = gitConfig;
  return execFileSync("gh", ["api", `repos/${user}/${repo}/commits/${sha}`, "--jq", ".author.login // empty"], {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "ignore"],
    timeout: 10_000,
  });
}

/** A logged change as the page has it: its author's GitHub username in place of their email. */
export function credited({ email, ...change }: LoggedChange, find: (c: LoggedChange) => string | undefined): Change {
  const login = find({ email, ...change });
  return login ? { ...change, login } : change;
}
