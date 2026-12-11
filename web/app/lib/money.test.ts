import assert from "node:assert/strict";
import { test } from "node:test";

import {
  exponent,
  formatAmount,
  formatRate,
  isCurrency,
  majorToMinor,
  minorToMajor,
  otherCurrency,
  UNITS,
  unitLabel,
  unitName,
} from "./money.ts";

test("a currency's minor unit is two places, but for those the API's table says otherwise", () => {
  assert.equal(exponent("USD"), 2);
  assert.equal(exponent("EUR"), 2);
  assert.equal(exponent("JPY"), 0);
  assert.equal(exponent("KRW"), 0);
  assert.equal(exponent("KWD"), 3);
  assert.equal(exponent("TND"), 3);
  assert.equal(exponent("CLF"), 4);
  assert.equal(exponent("UYW"), 4);
  assert.equal(exponent("XYZ"), 2);
});

test("a currency's code is three capitals", () => {
  assert.ok(isCurrency("USD"));
  assert.equal(isCurrency("usd"), false);
  assert.equal(isCurrency("US"), false);
  assert.equal(isCurrency("USDX"), false);
});

test("a price typed in major units is the API's minor units, exactly", () => {
  assert.equal(majorToMinor("125.5", "USD"), "12550");
  assert.equal(majorToMinor("125.50", "USD"), "12550");
  assert.equal(majorToMinor("125", "USD"), "12500");
  assert.equal(majorToMinor(" 1,250.00 ", "USD"), "125000");
  assert.equal(majorToMinor("0", "USD"), "0");
  assert.equal(majorToMinor("0.05", "USD"), "5");
  assert.equal(majorToMinor(".5", "USD"), "50");
  assert.equal(majorToMinor("0.0035", "USD"), "0.35");
  assert.equal(majorToMinor("0.12345678901234", "USD"), "12.345678901234");
  assert.equal(majorToMinor("1999", "JPY"), "1999");
  assert.equal(majorToMinor("1.5", "JPY"), "1.5");
  assert.equal(majorToMinor("1.234", "KWD"), "1234");
  assert.equal(majorToMinor("2.0001", "CLF"), "20001");
  // Past what floats keep: still exact.
  assert.equal(majorToMinor("123456789012345.67", "USD"), "12345678901234567");
});

test("anything else isn't a price: words, signs, too many places", () => {
  for (const s of ["", ".", "abc", "-5", "1e3", "1.2.3", "$5", "0.123456789012345"]) {
    assert.equal(majorToMinor(s, "USD"), undefined, s);
  }
});

test("a price in minor units reads in major units, with the currency's places at least", () => {
  assert.equal(minorToMajor("12550", "USD"), "125.50");
  assert.equal(minorToMajor("12500", "USD"), "125.00");
  assert.equal(minorToMajor("5", "USD"), "0.05");
  assert.equal(minorToMajor("0", "USD"), "0.00");
  assert.equal(minorToMajor("0.35", "USD"), "0.0035");
  assert.equal(minorToMajor("1999", "JPY"), "1999");
  assert.equal(minorToMajor("1.5", "JPY"), "1.5");
  assert.equal(minorToMajor("1234", "KWD"), "1.234");
  assert.equal(minorToMajor("20001", "CLF"), "2.0001");
  assert.equal(minorToMajor("12345678901234567", "USD"), "123456789012345.67");
  assert.equal(minorToMajor("nope", "USD"), undefined);
});

test("the two are each other's way back", () => {
  for (const [major, currency] of [
    ["125.50", "USD"],
    ["0.0035", "USD"],
    ["1999", "JPY"],
    ["1.234", "KWD"],
  ]) {
    assert.equal(minorToMajor(majorToMinor(major, currency) ?? "", currency), major);
  }
});

test("a rate reads as its price per its unit", () => {
  assert.equal(formatRate({ amount: "12500", currency: "USD", per: "each" }), "$125.00 each");
  assert.equal(formatRate({ amount: "9500", currency: "USD", per: "hour" }), "$95.00 / hour");
  assert.equal(formatRate({ amount: "0.35", currency: "USD", per: "square_foot" }), "$0.0035 / sq ft");
  assert.equal(formatRate({ amount: "1999", currency: "JPY", per: "each" }), "¥1,999 each");
  assert.equal(formatRate({ amount: "1250", currency: "KWD", per: "liter" }), "KWD 1.250 / L");
  assert.equal(formatRate({ amount: "12500", currency: "USD", per: "furlong" }), "$125.00 / furlong");
});

test("an amount reads in its currency's way", () => {
  assert.equal(formatAmount({ amount: 12500, currency: "USD" }), "$125.00");
  assert.equal(formatAmount({ amount: 1999, currency: "JPY" }), "¥1,999");
  assert.equal(formatAmount({ amount: -250, currency: "USD" }), "-$2.50");
  assert.equal(formatAmount({ amount: 0, currency: "EUR" }), "€0.00");
  assert.equal(formatAmount({ amount: 12500, currency: "EUR" }, "de-DE"), "125,00 €");
});

test("every unit the API knows has a label and a name, and one it doesn't is as written", () => {
  assert.equal(UNITS.length, 27);
  assert.equal(new Set(UNITS.map((u) => u.key)).size, 27);
  assert.equal(unitLabel("square_foot"), "sq ft");
  assert.equal(unitLabel("each"), "each");
  assert.equal(unitName("gallon"), "Gallon (gal)");
  assert.equal(unitLabel("furlong"), "furlong");
});

test("a currency is worth saying only where it isn't the workspace's", () => {
  assert.equal(otherCurrency("CAD"), "CAD");
  assert.equal(otherCurrency("USD"), undefined);
  assert.equal(otherCurrency(null), undefined);
  assert.equal(otherCurrency(""), undefined);
  assert.equal(otherCurrency("USD", "EUR"), "USD");
});
