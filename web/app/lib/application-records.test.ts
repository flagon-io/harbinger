import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type AppliedAt,
  type AppliedFields,
  type ApplicationRecord,
  type Jurisdiction,
  type RegulatedProduct,
  appliedAtOf,
  appliedBody,
  appliedFieldsOf,
  applicatorOf,
  blankFields,
  chainOf,
  fieldsFromRecord,
  jurisdictionFor,
  nextProduct,
  recordsApiQuery,
  recordsFilter,
  recordsPageQuery,
  reportQuery,
  requiredInputs,
} from "./application-records.ts";

const delaware: Jurisdiction = {
  id: "jurisdiction_01kc54x3swfmn9p7jcbnq7z2mv",
  code: "US-DE",
  name: "Delaware",
  required_fields: ["product.registration_number", "weather.wind_speed", "location", "applicator.license_number"],
  retention_years: 3,
};
const lax: Jurisdiction = {
  ...delaware,
  id: "jurisdiction_01kc54x3swfmn9p7jcbnq7z2mw",
  code: "US-MD",
  name: "Maryland",
  required_fields: [],
};

const product: RegulatedProduct = {
  id: "item_01kc54x3swfmn9p7jcbnq7z2mv",
  name: "Sample Concentrate",
  registration_number: "12345-678",
  active_ingredient: "Ingredient A 7.9%",
};
const unregistered: RegulatedProduct = { ...product, id: "item_01kc54x3swfmn9p7jcbnq7z2mw", registration_number: "" };

const at: AppliedAt = {
  visitId: "visit_01kc54x3swfmn9p7jcbnq7z2mv",
  customer: { name: "Dana Whitfield" },
  place: {
    address: { country: "US", lines: ["1418 Larkspur Lane"], locality: "Newark", region: "DE", postal_code: "19711" },
    point: { longitude: -75.75, latitude: 39.68 },
  },
  zone: "America/New_York",
};
const applicator = { id: "user_01kc54x3swfmn9p7jcbnq7z2mv", name: "Sam Ortega" };
const now = Date.parse("2027-01-12T15:00:00Z");

function filled(more: Partial<AppliedFields> = {}): AppliedFields {
  return {
    ...blankFields({ jurisdiction: "US-DE", license: "DE-48213", zone: at.zone, now }),
    "product.item_id": product.id,
    "amount.value": "1.5",
    "amount.unit": "fl oz",
    location: "Back perimeter",
    "weather.wind_speed.value": "5",
    applied_at: "2027-01-12T09:30",
    ...more,
  };
}

const build = (fields: AppliedFields, more: { correctsId?: string; at?: AppliedAt } = {}) =>
  appliedBody({
    id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mv",
    fields,
    jurisdictions: [delaware, lax],
    products: [product, unregistered],
    at: more.at ?? at,
    applicator,
    recorded: { at: "2027-01-12T14:31:00Z" },
    correctsId: more.correctsId,
    now,
  });

test("a place's jurisdiction is found by its country and region, when the workspace has it", () => {
  assert.equal(jurisdictionFor(at.place.address, [lax, delaware])?.code, "US-DE");
  assert.equal(jurisdictionFor({ ...at.place.address!, region: "PA" }, [lax, delaware]), undefined);
  assert.equal(jurisdictionFor(null, [delaware]), undefined);
});

test("what a jurisdiction requires is required in the form, a quantity's unit with its value", () => {
  const required = requiredInputs(delaware);
  for (const f of ["weather.wind_speed.value", "weather.wind_speed.unit", "location", "applicator.license_number"]) {
    assert.ok(required.has(f as keyof AppliedFields), f);
  }
  assert.ok(!required.has("target"));
  // What every record needs, whatever the jurisdiction.
  for (const f of ["product.item_id", "amount.value", "amount.unit", "applied_at"]) {
    assert.ok(requiredInputs(undefined).has(f as keyof AppliedFields), f);
  }
});

test("a record's body: the product copied from the catalog, the stop's place, the time as an instant", () => {
  const res = build(filled({ "rate.value": "0.75", "rate.unit": "fl oz/gal", target: "As on the label" }));
  assert.ok(res.ok, JSON.stringify(res));
  assert.deepEqual(res.body, {
    id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mv",
    jurisdiction: "US-DE",
    product: {
      item_id: product.id,
      name: "Sample Concentrate",
      registration_number: "12345-678",
      active_ingredient: "Ingredient A 7.9%",
    },
    amount: { value: "1.5", unit: "fl oz" },
    rate: { value: "0.75", unit: "fl oz/gal" },
    target: "As on the label",
    location: "Back perimeter",
    weather: { wind_speed: { value: "5", unit: "mph" } },
    applied_at: "2027-01-12T14:30:00Z",
    zone: "America/New_York",
    applicator: { user_id: applicator.id, name: "Sam Ortega", license_number: "DE-48213" },
    customer: { name: "Dana Whitfield" },
    place: { address: at.place.address, point: at.place.point },
    visit_id: at.visitId,
    recorded: { at: "2027-01-12T14:31:00Z" },
  });
});

test("a job's stop records the job, beside or instead of a visit", () => {
  const res = build(filled(), { at: { ...at, visitId: undefined, jobId: "job_01kc54x3swfmn9p7jcbnq7z2mv" } });
  assert.ok(res.ok);
  assert.equal(res.body.job_id, "job_01kc54x3swfmn9p7jcbnq7z2mv");
  assert.equal(res.body.visit_id, undefined);
});

test("what the jurisdiction requires and the form lacks is marked on its field", () => {
  const res = build(filled({ location: "", "weather.wind_speed.value": "", "applicator.license_number": "" }));
  assert.ok(!res.ok);
  assert.deepEqual(Object.keys(res.errors).sort(), [
    "applicator.license_number",
    "location",
    "weather.wind_speed.value",
  ]);
  assert.match(res.errors.location, /Delaware requires it/);
  // Another jurisdiction requires none of it.
  assert.ok(build(filled({ jurisdiction: "US-MD", location: "", "weather.wind_speed.value": "" })).ok);
});

test("a product without what the jurisdiction requires of it is refused on the product, saying why", () => {
  const res = build(filled({ "product.item_id": unregistered.id }));
  assert.ok(!res.ok);
  assert.match(res.errors["product.item_id"], /registration number/);
});

test("what the stop can't give is named on the jurisdiction", () => {
  const res = build(filled(), { at: { ...at, visitId: undefined } });
  assert.ok(res.ok, "Delaware doesn't require a visit");
  const strict = appliedBody({
    id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mv",
    fields: filled(),
    jurisdictions: [{ ...delaware, required_fields: ["job_id", "customer.id"] }],
    products: [product],
    at,
    applicator,
    recorded: { at: "2027-01-12T14:31:00Z" },
    now,
  });
  assert.ok(!strict.ok);
  assert.match(strict.errors.jurisdiction, /the job, the customer/);
});

test("numbers, units and the time are checked before asking", () => {
  const res = build(
    filled({
      "amount.value": "1.5.0",
      "rate.value": "2",
      "rate.unit": "",
      "weather.temperature.value": "hot",
      applied_at: "2027-01-13T09:30",
    }),
  );
  assert.ok(!res.ok);
  assert.deepEqual(Object.keys(res.errors).sort(), [
    "amount.value",
    "applied_at",
    "rate.unit",
    "weather.temperature.value",
  ]);
  const empty = build(filled({ "amount.value": "", "amount.unit": "", "product.item_id": "", jurisdiction: "" }));
  assert.ok(!empty.ok);
  assert.deepEqual(Object.keys(empty.errors).sort(), ["amount.value", "jurisdiction", "product.item_id"]);
});

test("a correction names what it corrects, and says why", () => {
  const corrects = "apprecord_01kc54x3swfmn9p7jcbnq7z2mw";
  const res = build(filled(), { correctsId: corrects });
  assert.ok(!res.ok);
  assert.ok(res.errors.notes);
  const fixed = build(filled({ notes: "Amount was 1.5, not 15." }), { correctsId: corrects });
  assert.ok(fixed.ok);
  assert.equal(fixed.body.corrects_id, corrects);
});

const made: ApplicationRecord = {
  id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mv",
  corrects_id: null,
  corrected_by_id: null,
  jurisdiction: "US-DE",
  product: { item_id: product.id, name: product.name, registration_number: "12345-678", active_ingredient: "" },
  amount: { value: "1.5", unit: "fl oz" },
  rate: null,
  area: { value: "2400", unit: "sq ft" },
  target: "",
  method: "Spray",
  weather: { temperature: { value: "62", unit: "F" }, wind_speed: null, wind_direction: "NW", conditions: "" },
  applied_at: "2027-01-12T14:30:00Z",
  zone: "America/New_York",
  applicator: { user_id: applicator.id, name: "Sam Ortega", license_number: "DE-48213" },
  customer: { id: null, name: "Dana Whitfield" },
  place: { id: null, address: at.place.address, point: null },
  location: "Kitchen",
  visit_id: at.visitId ?? null,
  job_id: null,
  notes: "First made.",
  recorded: { at: "2027-01-12T14:31:00Z" },
  received_at: "2027-01-12T14:31:02Z",
  created_by: applicator.id,
  version: 1,
};

test("a correction's form starts from the record, its time on its own clock, its notes for why", () => {
  const f = fieldsFromRecord(made);
  assert.equal(f.applied_at, "2027-01-12T09:30");
  assert.equal(f["area.value"], "2400");
  assert.equal(f["weather.wind_direction"], "NW");
  assert.equal(f.notes, "");
  const where = appliedAtOf(made);
  assert.equal(where.visitId, made.visit_id);
  assert.equal(where.place.point, null);
  const res = build(
    { ...f, "weather.wind_speed.value": "4", notes: "Wind was 4." },
    { at: where, correctsId: made.id },
  );
  assert.ok(res.ok, JSON.stringify(res));
  assert.equal(res.body.applied_at, made.applied_at);
  assert.deepEqual(applicatorOf({ ...made, applicator: { ...made.applicator, user_id: null } }), {
    name: "Sam Ortega",
  });
});

test("the next product keeps the place and the day, and clears the product and its amounts", () => {
  const next = nextProduct(filled({ "rate.value": "2", "rate.unit": "oz/gal", notes: "x" }));
  assert.equal(next["product.item_id"], "");
  assert.equal(next["amount.value"], "");
  assert.equal(next["rate.value"], "");
  assert.equal(next.location, "Back perimeter");
  assert.equal(next["weather.wind_speed.value"], "5");
  assert.equal(next.notes, "");
});

test("a form's fields are read trimmed, by their names", () => {
  const form = new FormData();
  form.set("amount.value", " 2 ");
  form.set("location", " Kitchen ");
  const f = appliedFieldsOf(form);
  assert.equal(f["amount.value"], "2");
  assert.equal(f.location, "Kitchen");
  assert.equal(f.target, "");
});

test("a chain reads back from the latest to the first", async () => {
  const second = { ...made, id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mw", corrects_id: made.id };
  const third = { ...made, id: "apprecord_01kc54x3swfmn9p7jcbnq7z2mx", corrects_id: second.id };
  const byId = new Map([made, second, third].map((r) => [r.id, r]));
  const chain = await chainOf(third, async (id) => byId.get(id));
  assert.deepEqual(
    chain.map((r) => r.id),
    [third.id, second.id, made.id],
  );
});

test("the list's filters are read from the page's query, and become the API's, dates in the zone", () => {
  const filter = recordsFilter({
    from: "2027-01-01",
    until: "2027-01-31",
    applicator: applicator.id,
    product: "not-an-item",
  });
  assert.deepEqual(filter, { from: "2027-01-01", until: "2027-01-31", applicator: applicator.id });
  assert.equal(
    recordsApiQuery(filter, "America/New_York", "abc"),
    `?applied_from=2027-01-01T05%3A00%3A00Z&applied_until=2027-02-01T05%3A00%3A00Z&applicator_id=${applicator.id}&cursor=abc`,
  );
  assert.equal(recordsPageQuery({}, "UTC"), "");
  assert.equal(recordsPageQuery({ from: "2027-01-01" }, "UTC"), "?from=2027-01-01&tz=UTC");
});

test("the report asks for a jurisdiction's window of dates, both included, or nothing it can't read", () => {
  assert.equal(
    reportQuery({ jurisdiction: "US-DE", from: "2027-01-01", until: "2027-03-31", zone: "UTC" }),
    "?jurisdiction=US-DE&from=2027-01-01T00%3A00%3A00Z&until=2027-04-01T00%3A00%3A00Z",
  );
  assert.equal(reportQuery({ jurisdiction: "US-DE", from: "2027-03-31", until: "2027-01-01", zone: "UTC" }), undefined);
  assert.equal(reportQuery({ jurisdiction: "us de", from: "2027-01-01", until: "2027-01-02", zone: "UTC" }), undefined);
});
