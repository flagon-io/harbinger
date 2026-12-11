"use client";

import { MapPinIcon, PencilLineIcon, PlusIcon, XIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Combobox,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
} from "@harbinger/ui/components/ui/combobox";
import { FieldDescription, FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { type Address, COUNTRIES, MAX_ADDRESS_LINES } from "@/lib/customers";
import { errorFor } from "@/lib/forms";
import {
  MIN_QUERY,
  type PlacedAddress,
  type Point,
  type Suggestion,
  pinFits,
  pointLabel,
  precisionLabel,
  routable,
  suggestionAddress,
  suggestionLine,
} from "@/lib/places";

import { locateAddress, suggestAddresses } from "./actions";

// What the search offers: the geocoder's suggestions, then, always last, typing the address in yourself.
type Option = { key: string; suggestion?: Suggestion };
const MANUAL: Option = { key: "manual" };
const optionLabel = (o: Option) => (o.suggestion ? suggestionLine(o.suggestion) : "");
const sameOption = (a: Option, b: Option) => a.key === b.key;

// The suggestions for what's typed, asked a moment after typing stops; a later answer never replaces a newer one.
function useSuggestions(workspaceId: string, country: string) {
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<{ options: Option[]; attribution: string }>({ options: [], attribution: "" });
  const asked = useRef(0);
  useEffect(() => {
    const n = ++asked.current;
    if (query.trim().length < MIN_QUERY) {
      return;
    }
    const timer = setTimeout(() => {
      void suggestAddresses(workspaceId, query, country).then((s) => {
        if (n === asked.current) {
          setFound({
            options: s.suggestions.map((suggestion, i) => ({ key: `${i}:${suggestionLine(suggestion)}`, suggestion })),
            attribution: s.attribution,
          });
        }
      });
    }, 250);
    return () => clearTimeout(timer);
  }, [workspaceId, country, query]);
  const options = query.trim().length < MIN_QUERY ? [MANUAL] : [...found.options, MANUAL];
  return { options, attribution: found.attribution, setQuery };
}

type Line = { key: number; value: string };
const toLines = (lines: string[]): Line[] => (lines.length ? lines : [""]).map((value, key) => ({ key, value }));

/**
 * An address captured as the playbook has it (docs/engineering/places.md): find it as you type, from the workspace's
 * geocoder, or type it in yourself, always offered last; check its parts, in its country's shape; then see where it
 * is on the map, how closely, and put a pin where to go in, within the radius the address's point allows. The form
 * gets country, line (repeated), locality, region and postal_code, and pin_latitude and pin_longitude.
 *
 * The pin is two coordinates for now: a map to drop it on takes their place (PinFields) without changing what the
 * form sends.
 */
export function AddressCapture({
  id,
  workspaceId,
  initial,
  defaultCountry,
  initialPin,
  errors,
}: {
  /** the prefix of its controls' ids */
  id: string;
  workspaceId: string;
  /** the address being changed; none for a new one */
  initial?: Address;
  defaultCountry?: string;
  /** the pin the address's use has now, a person's; none when it's on the address's own point */
  initialPin?: Point;
  errors?: Record<string, string>;
}) {
  const [country, setCountry] = useState(initial?.country ?? defaultCountry ?? "US");
  const [lines, setLines] = useState<Line[]>(toLines(initial?.lines ?? []));
  const [locality, setLocality] = useState(initial?.locality ?? "");
  const [region, setRegion] = useState(initial?.region ?? "");
  const [postalCode, setPostalCode] = useState(initial?.postal_code ?? "");
  const [placed, setPlaced] = useState<PlacedAddress | null>();
  const [locating, setLocating] = useState(false);
  const firstLine = useRef<HTMLInputElement>(null);
  const { options, attribution, setQuery } = useSuggestions(workspaceId, country);

  // Any change to the address makes where it is a question again.
  const changed = () => setPlaced(undefined);

  function choose(o: Option | null) {
    if (!o) {
      return;
    }
    if (!o.suggestion) {
      firstLine.current?.focus();
      return;
    }
    const a = suggestionAddress(o.suggestion);
    setCountry(COUNTRIES.some((c) => c.code === a.country) ? a.country : country);
    setLines(toLines(a.lines));
    setLocality(a.locality ?? "");
    setRegion(a.region ?? "");
    setPostalCode(a.postal_code ?? "");
    changed();
  }

  async function locate() {
    setLocating(true);
    const found = await locateAddress(workspaceId, {
      country,
      lines: lines.map((l) => l.value.trim()).filter((l) => l !== ""),
      dependent_locality: null,
      locality: locality.trim() || null,
      region: region.trim() || null,
      postal_code: postalCode.trim() || null,
      sorting_code: null,
    });
    setLocating(false);
    setPlaced(found);
  }

  const linesError = errorFor(errors, "address.lines");
  return (
    <>
      <FormField
        id={`${id}-search`}
        label="Find the address"
        description={
          <>
            Type the number and street, then pick a match to fill in the rest; or type it in yourself below.
            {attribution && <span className="block">Suggestions {attribution}.</span>}
          </>
        }
      >
        {(control) => (
          <Combobox
            items={options}
            value={null}
            filter={null}
            itemToStringLabel={optionLabel}
            isItemEqualToValue={sameOption}
            onInputValueChange={setQuery}
            onValueChange={choose}
          >
            <ComboboxInput {...control} showTrigger={false} placeholder="1000 N King St" autoComplete="off" />
            <ComboboxContent>
              <ComboboxEmpty>No matches</ComboboxEmpty>
              <ComboboxList>
                {(o: Option) => (
                  <ComboboxItem key={o.key} value={o}>
                    {o.suggestion ? (
                      <span className="truncate">{suggestionLine(o.suggestion)}</span>
                    ) : (
                      <span className="flex items-center gap-2">
                        <PencilLineIcon aria-hidden />
                        Enter the address yourself
                      </span>
                    )}
                  </ComboboxItem>
                )}
              </ComboboxList>
            </ComboboxContent>
          </Combobox>
        )}
      </FormField>
      <FormField id={`${id}-country`} label="Country" error={errorFor(errors, "address.country")}>
        {(control) => (
          <NativeSelect
            {...control}
            name="country"
            required
            autoComplete="country"
            value={country}
            onChange={(e) => {
              setCountry(e.target.value);
              changed();
            }}
          >
            {COUNTRIES.map((c) => (
              <NativeSelectOption key={c.code} value={c.code}>
                {c.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <FieldSet className="gap-3">
        <FieldLegend variant="label">Address lines</FieldLegend>
        <ul className="flex flex-col gap-2">
          {lines.map((line, i) => (
            <li key={line.key} className="flex items-center gap-2">
              <label htmlFor={`${id}-line-${line.key}`} className="sr-only">
                Address line {i + 1}
              </label>
              <Input
                ref={i === 0 ? firstLine : undefined}
                id={`${id}-line-${line.key}`}
                name="line"
                required={i === 0}
                maxLength={200}
                autoComplete={i < 3 ? `address-line${i + 1}` : "off"}
                value={line.value}
                onChange={(e) => {
                  setLines((all) => all.map((l) => (l.key === line.key ? { ...l, value: e.target.value } : l)));
                  changed();
                }}
                aria-invalid={i === 0 && linesError ? true : undefined}
                aria-describedby={i === 0 && linesError ? `${id}-lines-error` : undefined}
                className="min-w-0 flex-1"
              />
              {i > 0 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon"
                  aria-label={`Remove address line ${i + 1}`}
                  onClick={() => {
                    setLines((all) => all.filter((l) => l.key !== line.key));
                    changed();
                  }}
                >
                  <XIcon aria-hidden />
                </Button>
              )}
            </li>
          ))}
        </ul>
        <FieldError id={`${id}-lines-error`}>{linesError}</FieldError>
        {lines.length < MAX_ADDRESS_LINES && (
          <div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() =>
                setLines((all) => [...all, { key: Math.max(-1, ...all.map((l) => l.key)) + 1, value: "" }])
              }
            >
              <PlusIcon aria-hidden data-icon="inline-start" />
              Add a line
            </Button>
          </div>
        )}
      </FieldSet>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id={`${id}-locality`} label="Town or city" error={errorFor(errors, "address.locality")}>
          {(control) => (
            <Input
              {...control}
              name="locality"
              maxLength={100}
              autoComplete="address-level2"
              value={locality}
              onChange={(e) => {
                setLocality(e.target.value);
                changed();
              }}
            />
          )}
        </FormField>
        <FormField id={`${id}-region`} label="State, province or region" error={errorFor(errors, "address.region")}>
          {(control) => (
            <Input
              {...control}
              name="region"
              maxLength={100}
              autoComplete="address-level1"
              value={region}
              onChange={(e) => {
                setRegion(e.target.value);
                changed();
              }}
            />
          )}
        </FormField>
        <FormField id={`${id}-postal-code`} label="Postal code" error={errorFor(errors, "address.postal_code")}>
          {(control) => (
            <Input
              {...control}
              name="postal_code"
              maxLength={20}
              autoComplete="postal-code"
              value={postalCode}
              onChange={(e) => {
                setPostalCode(e.target.value);
                changed();
              }}
            />
          )}
        </FormField>
      </div>
      <FieldSet className="gap-3">
        <FieldLegend variant="label">On the map</FieldLegend>
        <div className="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void locate()}
            disabled={locating || lines.every((l) => l.value.trim() === "")}
          >
            {locating ? <Spinner aria-hidden /> : <MapPinIcon aria-hidden data-icon="inline-start" />}
            Find it on the map
          </Button>
        </div>
        <p role="status" className="text-sm text-muted-foreground">
          {placedMessage(placed)}
        </p>
        <PinFields id={id} placed={placed ?? undefined} initialPin={initialPin} error={errorFor(errors, "point")} />
      </FieldSet>
    </>
  );
}

// What finding the address on the map found, in words: nothing until it's asked.
function placedMessage(placed: PlacedAddress | null | undefined): string {
  if (placed === undefined) {
    return "";
  }
  if (placed === null) {
    return "It couldn't be looked up just now. Saving it still works.";
  }
  if (!placed.location) {
    return "It isn't on the map yet: it's looked up again in the background. Put a pin where to go in to place it now.";
  }
  const { point, precision } = placed.location;
  const coarse = routable(precision) ? "" : " Too coarse to route to: put a pin where to go in.";
  return `${precisionLabel(precision)}, at ${pointLabel(point)}.${coarse}`;
}

/**
 * Where to go in, if not at the address's point: a person's pin, as two coordinates, within the address's pin radius.
 * The seam a map takes over: it sets the same two fields.
 */
function PinFields({
  id,
  placed,
  initialPin,
  error,
}: {
  id: string;
  placed?: PlacedAddress;
  initialPin?: Point;
  error?: string;
}) {
  const [latitude, setLatitude] = useState(initialPin ? String(initialPin.latitude) : "");
  const [longitude, setLongitude] = useState(initialPin ? String(initialPin.longitude) : "");
  const lat = Number(latitude);
  const lng = Number(longitude);
  const pinned = latitude.trim() !== "" && longitude.trim() !== "" && Number.isFinite(lat) && Number.isFinite(lng);
  const tooFar = pinned && placed ? !pinFits({ latitude: lat, longitude: lng }, placed) : false;
  const radius = placed?.location && placed.pin_radius_metres > 0 ? placed.pin_radius_metres : 0;
  const hint = radius
    ? `Optional: where to go in, within ${radius} metres of the address's point.`
    : "Optional: where to go in, if not at the address's point.";
  const errorId = `${id}-pin-error`;
  const describedBy = `${id}-pin-description${error || tooFar ? ` ${errorId}` : ""}`;
  return (
    <FieldSet className="gap-2">
      <FieldLegend variant="label">Entrance pin</FieldLegend>
      <FieldDescription id={`${id}-pin-description`}>{hint}</FieldDescription>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id={`${id}-pin-latitude`} label="Latitude">
          {(control) => (
            <Input
              {...control}
              name="pin_latitude"
              inputMode="decimal"
              autoComplete="off"
              placeholder="39.744700"
              value={latitude}
              onChange={(e) => setLatitude(e.target.value)}
              aria-describedby={describedBy}
              aria-invalid={error || tooFar ? true : undefined}
            />
          )}
        </FormField>
        <FormField id={`${id}-pin-longitude`} label="Longitude">
          {(control) => (
            <Input
              {...control}
              name="pin_longitude"
              inputMode="decimal"
              autoComplete="off"
              placeholder="-75.546600"
              value={longitude}
              onChange={(e) => setLongitude(e.target.value)}
              aria-describedby={describedBy}
              aria-invalid={error || tooFar ? true : undefined}
            />
          )}
        </FormField>
      </div>
      <FieldError id={errorId}>
        {error ?? (tooFar ? `It's more than ${radius} metres from the address's point.` : undefined)}
      </FieldError>
      {(latitude !== "" || longitude !== "") && (
        <div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              setLatitude("");
              setLongitude("");
            }}
          >
            Clear the pin
          </Button>
        </div>
      )}
    </FieldSet>
  );
}
