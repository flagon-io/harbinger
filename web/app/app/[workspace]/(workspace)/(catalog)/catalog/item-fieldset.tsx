"use client";

import { FormField } from "@harbinger/ui/components/form-field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOptGroup, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import {
  ITEM_KINDS,
  type ItemFields,
  kindLabel,
  MAX_DURATION_MINUTES,
  TAX_BEHAVIORS,
  taxBehaviorLabel,
} from "@/lib/catalog";
import { errorFor } from "@/lib/forms";
import { COMMON_UNITS, CURRENCIES, UNITS, unitName } from "@/lib/money";

const currencyNames = new Intl.DisplayNames("en", { type: "currency" });

/** A currency as a form lists it: "USD · US Dollar". */
function currencyOption(code: string): string {
  try {
    return `${code} · ${currencyNames.of(code) ?? code}`;
  } catch {
    return code;
  }
}

const common = new Set<string>(COMMON_UNITS);

// An item's fields, for making one (its dialog) and changing it (its page) alike: what it is, its name and what it's
// for, its price per unit in major units, how long it takes when it's a service, and how tax applies. Each holds what's
// typed, by the API's own names, so the API's errors land on the field they're about.
export function ItemFieldset({
  idPrefix,
  values,
  onChange,
  errors,
  taxCode = false,
}: {
  idPrefix: string;
  values: ItemFields;
  onChange: (next: Partial<ItemFields>) => void;
  errors?: Record<string, string>;
  /** whether to show the tax code, which a new item leaves to its default */
  taxCode?: boolean;
}) {
  const currencies = CURRENCIES.includes(values.currency as (typeof CURRENCIES)[number])
    ? CURRENCIES
    : [values.currency, ...CURRENCIES];
  return (
    <>
      <FormField id={`${idPrefix}-kind`} label="Kind" error={errorFor(errors, "kind")}>
        {(control) => (
          <NativeSelect
            {...control}
            name="kind"
            value={values.kind}
            onChange={(e) => onChange({ kind: e.target.value })}
          >
            {ITEM_KINDS.map((k) => (
              <NativeSelectOption key={k} value={k}>
                {k === "service" ? "Service: work you perform" : "Product: something you supply"}
              </NativeSelectOption>
            ))}
            {!(ITEM_KINDS as readonly string[]).includes(values.kind) && (
              <NativeSelectOption value={values.kind}>{kindLabel(values.kind)}</NativeSelectOption>
            )}
          </NativeSelect>
        )}
      </FormField>
      <FormField id={`${idPrefix}-name`} label="Name" error={errorFor(errors, "name")}>
        {(control) => (
          <Input
            {...control}
            name="name"
            autoComplete="off"
            required
            maxLength={200}
            className="sm:max-w-md"
            value={values.name}
            onChange={(e) => onChange({ name: e.target.value })}
          />
        )}
      </FormField>
      <FormField
        id={`${idPrefix}-description`}
        label="Description"
        description="Optional: what it is, for whoever sells or does it, up to 2,000 characters."
        error={errorFor(errors, "description")}
      >
        {(control) => (
          <Textarea
            {...control}
            name="description"
            maxLength={2000}
            rows={3}
            value={values.description}
            onChange={(e) => onChange({ description: e.target.value })}
          />
        )}
      </FormField>
      <div className="grid gap-4 sm:grid-cols-3">
        <FormField
          id={`${idPrefix}-price`}
          label="Price"
          description="Per unit, such as 125.00."
          error={errorFor(errors, "unit_price.amount")}
        >
          {(control) => (
            <Input
              {...control}
              name="price"
              inputMode="decimal"
              autoComplete="off"
              required
              pattern="[0-9,]*\.?[0-9]*"
              value={values.price}
              onChange={(e) => onChange({ price: e.target.value })}
            />
          )}
        </FormField>
        <FormField id={`${idPrefix}-currency`} label="Currency" error={errorFor(errors, "unit_price.currency")}>
          {(control) => (
            <NativeSelect
              {...control}
              name="currency"
              className="w-full"
              value={values.currency}
              onChange={(e) => onChange({ currency: e.target.value })}
            >
              {currencies.map((c) => (
                <NativeSelectOption key={c} value={c}>
                  {currencyOption(c)}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
        <FormField id={`${idPrefix}-per`} label="Unit" error={errorFor(errors, "unit_price.per")}>
          {(control) => (
            <NativeSelect
              {...control}
              name="per"
              className="w-full"
              value={values.per}
              onChange={(e) => onChange({ per: e.target.value })}
            >
              <NativeSelectOptGroup label="Common">
                {COMMON_UNITS.map((u) => (
                  <NativeSelectOption key={u} value={u}>
                    {unitName(u)}
                  </NativeSelectOption>
                ))}
              </NativeSelectOptGroup>
              <NativeSelectOptGroup label="More units">
                {UNITS.filter((u) => !common.has(u.key)).map((u) => (
                  <NativeSelectOption key={u.key} value={u.key}>
                    {u.name}
                  </NativeSelectOption>
                ))}
              </NativeSelectOptGroup>
            </NativeSelect>
          )}
        </FormField>
      </div>
      {values.kind === "service" && (
        <FormField
          id={`${idPrefix}-duration`}
          label="Duration in minutes"
          description="Optional: how long it usually takes, such as 90 for 1 h 30 min."
          error={errorFor(errors, "duration")}
        >
          {(control) => (
            <Input
              {...control}
              name="duration"
              type="number"
              inputMode="numeric"
              min={1}
              max={MAX_DURATION_MINUTES}
              step={1}
              className="sm:max-w-40"
              value={values.duration}
              onChange={(e) => onChange({ duration: e.target.value })}
            />
          )}
        </FormField>
      )}
      {values.kind === "product" && (
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField
            id={`${idPrefix}-registration-number`}
            label="Registration number"
            description="Optional: a regulated product's number with its regulator, as its label gives it."
            error={errorFor(errors, "registration_number")}
          >
            {(control) => (
              <Input
                {...control}
                name="registration_number"
                autoComplete="off"
                maxLength={100}
                spellCheck={false}
                value={values.registration_number}
                onChange={(e) => onChange({ registration_number: e.target.value })}
              />
            )}
          </FormField>
          <FormField
            id={`${idPrefix}-active-ingredient`}
            label="Active ingredients"
            description="Optional: each with its share, as the label gives them."
            error={errorFor(errors, "active_ingredient")}
          >
            {(control) => (
              <Input
                {...control}
                name="active_ingredient"
                autoComplete="off"
                maxLength={500}
                value={values.active_ingredient}
                onChange={(e) => onChange({ active_ingredient: e.target.value })}
              />
            )}
          </FormField>
        </div>
      )}
      <FormField
        id={`${idPrefix}-tax-behavior`}
        label="Tax"
        description="Whether tax is added to the price, or already in it."
        error={errorFor(errors, "tax_behavior")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            name="tax_behavior"
            value={values.tax_behavior}
            onChange={(e) => onChange({ tax_behavior: e.target.value })}
          >
            {TAX_BEHAVIORS.map((t) => (
              <NativeSelectOption key={t} value={t}>
                {taxBehaviorLabel(t)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      {taxCode && (
        <FormField
          id={`${idPrefix}-tax-code`}
          label="Tax code"
          description="What it is to a tax provider, from its list of codes: general unless you say."
          error={errorFor(errors, "tax_code")}
        >
          {(control) => (
            <Input
              {...control}
              name="tax_code"
              autoComplete="off"
              required
              maxLength={100}
              spellCheck={false}
              className="font-mono sm:max-w-xs"
              value={values.tax_code}
              onChange={(e) => onChange({ tax_code: e.target.value })}
            />
          )}
        </FormField>
      )}
    </>
  );
}
