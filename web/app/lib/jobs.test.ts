import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addressLine,
  canUnschedule,
  chunks,
  customersPath,
  filtered,
  formatQuantity,
  formatTotals,
  isOpen,
  JOB_STATUSES,
  jobPatch,
  jobPath,
  jobsFilter,
  jobsPath,
  jobsQuery,
  localOf,
  newJobBody,
  nextStatuses,
  quantityOf,
  statusAction,
  statusLabel,
  statusTone,
  visitBody,
  visitJobIds,
  visitMinutes,
  visitTimes,
  type Visit,
  visitEnded,
  visitWhen,
} from "./jobs.ts";

const resource = "resource_01kc54x3swfmn9p7jcbnq7z2mv";

const visit: Visit = {
  id: "visit_01kc54x3swfmn9p7jcbnq7z2mv",
  job_id: "job_01kc54x3swfmn9p7jcbnq7z2mv",
  status: "scheduled",
  status_reason: null,
  start_at: { local: "2027-01-05T09:00:00", zone: "America/New_York" },
  end_at: { local: "2027-01-05T10:30:00", zone: "America/New_York" },
  start: "2027-01-05T14:00:00Z",
  end: "2027-01-05T15:30:00Z",
  window: null,
  technician: { resource_id: resource, name: "Morgan Hale" },
  booking_id: "booking_01kc54x3swfmn9p7jcbnq7z2mv",
  route_position: null,
  is_locked: false,
  arrived_at: null,
  completed_at: null,
  version: 1,
  created_at: "2026-12-08T09:30:00Z",
  updated_at: "2026-12-08T09:30:00Z",
};

test("a status reads as words, and one the app doesn't know as the API wrote it", () => {
  assert.deepEqual(JOB_STATUSES.map(statusLabel), ["New", "Scheduled", "In progress", "Done", "Cancelled"]);
  assert.equal(statusLabel("paused"), "paused");
  assert.equal(statusTone("in_progress"), "live");
  assert.equal(statusTone("done"), "settled");
  assert.equal(statusTone("cancelled"), "failed");
  assert.equal(statusTone("new"), "pending");
});

test("a job moves only where the API lets it, and its buttons say how", () => {
  assert.deepEqual(nextStatuses("new"), ["in_progress", "cancelled"]);
  assert.deepEqual(nextStatuses("scheduled"), ["in_progress", "cancelled"]);
  assert.deepEqual(nextStatuses("in_progress"), ["done", "cancelled"]);
  assert.deepEqual(nextStatuses("cancelled"), ["new"]);
  assert.deepEqual(nextStatuses("done"), []);
  assert.deepEqual(nextStatuses("paused"), []);
  assert.deepEqual(
    ["in_progress", "done", "cancelled", "new"].map((s) => statusAction(s as never)),
    ["Start work", "Mark done", "Cancel job", "Reopen"],
  );
});

test("a job is open until it's done or cancelled, and unscheduled only before the work starts", () => {
  assert.equal(isOpen("new"), true);
  assert.equal(isOpen("in_progress"), true);
  assert.equal(isOpen("done"), false);
  assert.equal(isOpen("cancelled"), false);
  assert.equal(canUnschedule({ status: "scheduled", visit }), true);
  assert.equal(canUnschedule({ status: "in_progress", visit }), false);
  assert.equal(canUnschedule({ status: "new", visit: null }), false);
});

test("a page's filters are what the API knows, and nothing else", () => {
  assert.deepEqual(jobsFilter({}), {});
  assert.deepEqual(jobsFilter({ status: "scheduled,new,paused", technician: resource, q: "  tune " }), {
    status: ["new", "scheduled"],
    technician: resource,
    q: "tune",
  });
  assert.deepEqual(jobsFilter({ status: "paused", technician: "job_01kc54x3swfmn9p7jcbnq7z2mv", q: "  " }), {});
  assert.deepEqual(jobsFilter({ status: ["new", "done"], q: ["a", "b"] }), {});
  assert.equal(jobsFilter({ q: "x".repeat(300) }).q?.length, 200);
  assert.equal(filtered({}), false);
  assert.equal(filtered({ status: ["done"] }), true);
});

test("the list's query carries the filters and the cursor, each only when it's there", () => {
  assert.equal(jobsQuery({}), "");
  assert.equal(jobsQuery({ status: ["new", "scheduled"] }), "?status=new%2Cscheduled");
  assert.equal(
    jobsQuery({ technician: resource, q: "a b&c" }, "x/y"),
    `?technician=${resource}&q=a+b%26c&cursor=x%2Fy`,
  );
  assert.equal(jobsQuery({ ids: ["job_a", "job_b"], limit: 100 }), "?id=job_a%2Cjob_b&limit=100");
});

test("the API's paths name the workspace, the job and what's under it", () => {
  assert.equal(jobsPath("workspace_1"), "/workspaces/workspace_1/jobs");
  assert.equal(jobsPath("workspace_1", "job_2"), "/workspaces/workspace_1/jobs/job_2");
  assert.equal(
    jobPath("workspace_1", "job_2", "lines", "jobline_3"),
    "/workspaces/workspace_1/jobs/job_2/lines/jobline_3",
  );
  assert.equal(jobPath("workspace_1", "job_2", "visit"), "/workspaces/workspace_1/jobs/job_2/visit");
  assert.equal(customersPath("workspace_1"), "/workspaces/workspace_1/customers");
  assert.equal(customersPath("workspace_1", "customer_2"), "/workspaces/workspace_1/customers/customer_2/places");
});

test("an address reads on one line, leaving out what it hasn't", () => {
  assert.equal(
    addressLine({
      country: "US",
      lines: ["1 Example Way", "Unit 2"],
      locality: "Wilmington",
      region: "DE",
      postal_code: "19801",
    }),
    "1 Example Way, Unit 2, Wilmington, DE 19801",
  );
  assert.equal(
    addressLine({ country: "US", lines: ["1 Example Way"], locality: null, region: "", postal_code: null }),
    "1 Example Way",
  );
});

test("a quantity reads in its unit, and totals in their currencies", () => {
  assert.equal(formatQuantity({ value: "2", unit: "each" }), "2");
  assert.equal(formatQuantity({ value: "1.5", unit: "hour" }), "1.5 hour");
  assert.equal(formatQuantity({ value: "3", unit: "square_foot" }), "3 sq ft");
  assert.equal(formatTotals([]), "None");
  assert.equal(formatTotals([{ amount: 12550, currency: "USD" }]), "$125.50");
  assert.equal(
    formatTotals([
      { amount: 12550, currency: "USD" },
      { amount: 1000, currency: "EUR" },
    ]),
    "$125.50 + €10.00",
  );
});

test("a quantity is an exact decimal greater than zero", () => {
  assert.equal(quantityOf(" 2 "), "2");
  assert.equal(quantityOf("1.25"), "1.25");
  assert.equal(quantityOf("0"), undefined);
  assert.equal(quantityOf("0.0"), undefined);
  assert.equal(quantityOf("-1"), undefined);
  assert.equal(quantityOf("1e3"), undefined);
  assert.equal(quantityOf(""), undefined);
});

test("a new job's body names its customer and place, with a line for each item chosen", () => {
  const form = new FormData();
  form.set("summary", " Spring tune-up ");
  form.set("customer_id", "customer_1");
  form.set("place_id", "place_1");
  form.append("item_id", "item_1");
  form.append("item_id", "item_2");
  assert.deepEqual(newJobBody(form), {
    body: {
      summary: "Spring tune-up",
      customer_id: "customer_1",
      place_id: "place_1",
      lines: [{ item_id: "item_1" }, { item_id: "item_2" }],
    },
  });
  form.set("notes", "Gate code 4471.");
  form.delete("item_id");
  const made = newJobBody(form);
  assert.ok("body" in made);
  assert.equal(made.body.notes, "Gate code 4471.");
  assert.equal(made.body.lines, undefined);
});

test("a new job's summary, customer and place are checked before asking", () => {
  assert.deepEqual(newJobBody(new FormData()), {
    errors: {
      summary: "Say what the job is.",
      customer_id: "Choose who it's for.",
      place_id: "Choose where it's done.",
    },
  });
});

test("a job's patch sends only what changed, clearing notes with null", () => {
  const job = { summary: "Tune-up", notes: "Gate code 4471." };
  assert.deepEqual(jobPatch(job, { summary: " Tune-up ", notes: "Gate code 4471." }), { patch: {} });
  assert.deepEqual(jobPatch(job, { summary: "Tune-up, both units", notes: "" }), {
    patch: { summary: "Tune-up, both units", notes: null },
  });
  assert.deepEqual(jobPatch(job, { summary: "", notes: "" }), { errors: { summary: "Say what the job is." } });
});

test("a datetime-local value is a local time, and anything else isn't", () => {
  assert.equal(localOf("2027-01-05T09:00"), "2027-01-05T09:00:00");
  assert.equal(localOf("2027-01-05T09:00:30"), "2027-01-05T09:00:00");
  assert.equal(localOf("2027-02-30T09:00"), undefined);
  assert.equal(localOf("2027-01-05T25:00"), undefined);
  assert.equal(localOf("tomorrow"), undefined);
});

test("a visit's body is the technician, the start in their zone, and the minutes only when typed", () => {
  assert.deepEqual(visitBody({ resource_id: resource, start: "2027-01-05T14:00", duration: "" }, "America/Denver"), {
    body: { resource_id: resource, start_at: { local: "2027-01-05T14:00:00", zone: "America/Denver" } },
  });
  assert.deepEqual(visitBody({ resource_id: resource, start: "2027-01-05T14:00", duration: "90" }, "UTC"), {
    body: { resource_id: resource, start_at: { local: "2027-01-05T14:00:00", zone: "UTC" }, duration: 5400 },
  });
  assert.deepEqual(visitBody({ resource_id: "", start: "", duration: "2" }, "UTC"), {
    errors: {
      resource_id: "Choose a technician.",
      start_at: "Enter when it starts.",
      duration: "Enter whole minutes, from 5 to 20,160, or leave it empty.",
    },
  });
});

test("a visit reads as its day and times, and knows its length", () => {
  assert.equal(visitMinutes(visit), 90);
  assert.equal(visitTimes(visit, "en-US"), "9:00 AM – 10:30 AM");
  assert.equal(
    visitTimes({ ...visit, end_at: { local: "2027-01-06T01:00:00", zone: "America/New_York" } }, "en-US"),
    "9:00 AM – 1:00 AM (+1 d)",
  );
  assert.equal(visitWhen(visit, "en-US"), "Tue, Jan 5, 2027, 9:00 AM – 10:30 AM");
  assert.equal(visitEnded("on_site"), false);
  assert.deepEqual(["completed", "not_completed", "cancelled"].map(visitEnded), [true, true, true]);
  // One with no time yet says so, and has no length.
  const unplanned = { ...visit, start_at: null, end_at: null, start: null, end: null };
  assert.equal(visitMinutes(unplanned), null);
  assert.equal(visitTimes(unplanned, "en-US"), "No time yet");
  assert.equal(visitWhen(unplanned, "en-US"), "No time yet");
});

test("a day's bookings name the jobs they're visits of, each once", () => {
  assert.deepEqual(
    visitJobIds([
      { subject: { object: "fieldservice.job", id: "job_1" } },
      { subject: null },
      { subject: { object: "other.thing", id: "x_1" } },
      { subject: { object: "fieldservice.job", id: "job_2" } },
      { subject: { object: "fieldservice.job", id: "job_1" } },
    ]),
    ["job_1", "job_2"],
  );
});

test("a list splits into runs a query can name at once", () => {
  assert.deepEqual(chunks([1, 2, 3, 4, 5], 2), [[1, 2], [3, 4], [5]]);
  assert.deepEqual(chunks([]), []);
  assert.equal(chunks(Array.from({ length: 250 }, (_, i) => i)).length, 3);
});
