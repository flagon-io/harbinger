// A page of an object's list, as its actions answer the list's controls: kept out of the actions' own file, since
// everything a "use server" file exports is an action the browser can call.

/** A record as the object's list shows it: its ID, and its fields wherever that list puts them (views' valueOf). */
export type ListRecord = Record<string, unknown> & { id: string };

/** A page of records, with the next page's URL as its Link named it and the count when one was asked for. */
export type ListPage =
  | { ok: true; records: ListRecord[]; next?: string; total?: string }
  | { ok: false; status: number; message: string; requestId?: string; errors?: Record<string, string> };

/** Names for what a record's values point at, by ID: members', teams' and records'. */
export type Directory = { members: Record<string, string>; teams: Record<string, string> };
