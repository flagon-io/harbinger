import { Building2Icon, SearchIcon, UserIcon } from "lucide-react";
import type { Metadata } from "next";
import Link from "next/link";

import { SettingsList, ListRow } from "@harbinger/ui/components/list-row";
import { LocalTime } from "@harbinger/ui/components/local-time";
import { PageHeader } from "@harbinger/ui/components/page-header";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

import { access, can } from "@/lib/actions";
import { api, currentSession, orSignIn } from "@/lib/api";
import { SEARCH_MAX_LENGTH, searchTargets } from "@/lib/present";
import type { PersonResult, WorkspaceResult } from "@/lib/types";

export const metadata: Metadata = { title: "Search" };

// Finding someone (docs/engineering/operators.md#finding-someone): one box, for a person by their ID or an exact
// address, and a workspace by its ID, slug, name or a verified domain. Both lists are shown, each as the API found it:
// an address is matched exactly, never by its start, so the search can't list people, and what's shown of one is
// masked. The query travels in the page's address (?q=), so a search is a link; the operator log keeps only what kind
// of search it was and what it found, never what was typed. For support (and admins); anyone else is told so.
export default async function SearchPage({ searchParams }: PageProps<"/">) {
  const { operator } = await currentSession();
  const query = await searchParams;
  const raw = typeof query.q === "string" ? query.q : "";
  if (!can(operator.roles, access.search)) {
    return (
      <>
        <PageHeader title="Search">Finding people and workspaces is for support and admins.</PageHeader>
        <div className="flex flex-col gap-8">
          <p className="text-sm text-muted-foreground">
            Your roles don&apos;t include it. The{" "}
            <Link href="/operator-log" className="text-primary underline-offset-4 hover:underline">
              operator log
            </Link>{" "}
            has what you&apos;ve done.
          </p>
        </div>
      </>
    );
  }
  const { q, people, workspaces } = searchTargets(raw);
  const param = encodeURIComponent(q);
  const [peopleRes, workspacesRes] = await Promise.all([
    people ? api<PersonResult[]>("GET", `/operator/people?q=${param}`) : null,
    workspaces ? api<WorkspaceResult[]>("GET", `/operator/workspaces?q=${param}`) : null,
  ]);
  const found = {
    people: peopleRes ? (orSignIn(peopleRes, "/operator/people", "allow-404") ?? []) : [],
    workspaces: workspacesRes ? (orSignIn(workspacesRes, "/operator/workspaces", "allow-404") ?? []) : [],
  };
  return (
    <>
      <PageHeader title="Search">
        A person by their ID or exact address; a workspace by its ID, slug, name or a verified domain.
      </PageHeader>
      <div className="flex flex-col gap-8">
        <div role="search" aria-label="People and workspaces">
          <form method="get" action="/" className="flex flex-col gap-2 sm:flex-row">
            <label htmlFor="q" className="sr-only">
              Search for a person or a workspace
            </label>
            <Input
              id="q"
              name="q"
              type="search"
              defaultValue={q}
              maxLength={SEARCH_MAX_LENGTH}
              placeholder="ada@example.com, user_…, acme, example.com"
              autoComplete="off"
              spellCheck={false}
              className="sm:max-w-md"
            />
            <Button type="submit">
              <SearchIcon aria-hidden data-icon="inline-start" />
              Search
            </Button>
          </form>
        </div>
        {q && (
          <>
            <SettingsSection
              id="people"
              title="People"
              description={people ? undefined : "Not asked: what you typed is another kind of ID."}
            >
              {found.people.length === 0 ? (
                <p className="text-sm text-muted-foreground">No one is at that ID or address.</p>
              ) : (
                <SettingsList label="People found">
                  {found.people.map((person) => (
                    <ListRow
                      key={person.id}
                      icon={<UserIcon />}
                      title={
                        <Link href={`/people/${person.id}`} className="underline-offset-4 hover:underline">
                          {person.name ?? "No name given"}
                        </Link>
                      }
                      description={
                        <>
                          {person.email && <>{person.email} · </>}
                          <code className="font-mono text-xs">{person.id}</code>
                          {person.created_at && (
                            <>
                              {" "}
                              · Joined <LocalTime value={person.created_at} />
                            </>
                          )}
                        </>
                      }
                    />
                  ))}
                </SettingsList>
              )}
            </SettingsSection>
            <SettingsSection
              id="workspaces"
              title="Workspaces"
              description={workspaces ? undefined : "Not asked: what you typed is another kind of ID."}
            >
              {found.workspaces.length === 0 ? (
                <p className="text-sm text-muted-foreground">No workspace has that ID, slug, name or domain.</p>
              ) : (
                <SettingsList label="Workspaces found">
                  {found.workspaces.map((workspace) => (
                    <ListRow
                      key={workspace.id}
                      icon={<Building2Icon />}
                      title={
                        <Link href={`/workspaces/${workspace.id}`} className="underline-offset-4 hover:underline">
                          {workspace.name}
                        </Link>
                      }
                      description={
                        <>
                          {workspace.slug} · <code className="font-mono text-xs">{workspace.id}</code>
                        </>
                      }
                    />
                  ))}
                </SettingsList>
              )}
            </SettingsSection>
          </>
        )}
      </div>
    </>
  );
}
