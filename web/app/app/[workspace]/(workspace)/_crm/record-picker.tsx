"use client";

import { XIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import type { ControlProps } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Combobox,
  ComboboxChip,
  ComboboxChips,
  ComboboxChipsInput,
  ComboboxContent,
  ComboboxEmpty,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxTrigger,
  ComboboxValue,
  useComboboxAnchor,
} from "@harbinger/ui/components/ui/combobox";
import { InputGroupAddon, InputGroupButton } from "@harbinger/ui/components/ui/input-group";

import type { Choice } from "./choices";

type Find = (q: string) => Promise<Choice[]>;

// What a picker offers as someone types: the API's answer for the words, asked a moment after they stop typing, and
// what's chosen already, so it stays listed. The first answer is asked as the picker opens, and a later answer never
// replaces a newer one.
function useChoices(find: Find, chosen: readonly Choice[]) {
  const [found, setFound] = useState<Choice[]>([]);
  const [query, setQuery] = useState("");
  const asked = useRef(0);
  useEffect(() => {
    const n = ++asked.current;
    const timer = setTimeout(
      () => {
        void find(query).then((choices) => {
          if (n === asked.current) {
            setFound(choices);
          }
        });
      },
      query === "" ? 0 : 200,
    );
    return () => clearTimeout(timer);
  }, [find, query]);
  const ids = new Set(found.map((c) => c.id));
  return { items: [...chosen.filter((c) => !ids.has(c.id)), ...found], setQuery };
}

const same = (a: Choice, b: Choice) => a.id === b.id;
const label = (c: Choice) => c.name;

/**
 * One record chosen from the workspace's, by typing its name (a contact, a customer): searchable, so it works however
 * many there are. The form gets its ID in a hidden field, `name`; nothing when none is chosen.
 */
export function RecordPicker({
  control,
  name,
  find,
  initial,
  placeholder,
  empty,
  onChange,
}: {
  control: ControlProps;
  name: string;
  find: Find;
  initial?: Choice;
  placeholder: string;
  /** what the list says when nothing matches */
  empty: string;
  onChange?: (choice: Choice | null) => void;
}) {
  const [value, setValue] = useState<Choice | null>(initial ?? null);
  const { items, setQuery } = useChoices(find, value ? [value] : []);
  return (
    <>
      <Combobox
        items={items}
        value={value}
        filter={null}
        itemToStringLabel={label}
        isItemEqualToValue={same}
        onInputValueChange={(q) => setQuery(value && q === value.name ? "" : q)}
        onValueChange={(next) => {
          setValue(next);
          onChange?.(next);
        }}
      >
        <ComboboxInput {...control} showTrigger={false} placeholder={placeholder} className="w-full sm:max-w-md">
          {/* The input's own buttons, each named, where shadcn's say nothing to a screen reader. */}
          <InputGroupAddon align="inline-end">
            {value ? (
              <InputGroupButton
                size="icon-xs"
                variant="ghost"
                aria-label={`Clear ${value.name}`}
                onClick={() => {
                  setValue(null);
                  onChange?.(null);
                }}
              >
                <XIcon aria-hidden />
              </InputGroupButton>
            ) : (
              <InputGroupButton
                size="icon-xs"
                variant="ghost"
                className="data-pressed:bg-transparent"
                render={<ComboboxTrigger aria-label="Show matches" />}
              />
            )}
          </InputGroupAddon>
        </ComboboxInput>
        <ComboboxContent>
          <ComboboxEmpty>{empty}</ComboboxEmpty>
          <ComboboxList>
            {(c: Choice) => (
              <ComboboxItem key={c.id} value={c}>
                <span className="flex min-w-0 flex-col">
                  <span className="truncate">{c.name}</span>
                  <span className="truncate text-xs text-muted-foreground">{c.line}</span>
                </span>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      <input type="hidden" name={name} value={value?.id ?? ""} />
    </>
  );
}

/**
 * Several records chosen from the workspace's (a deal's contacts), each a chip, by typing their names. The form gets
 * each one's ID, `name` repeated.
 */
export function RecordsPicker({
  control,
  name,
  find,
  initial = [],
  placeholder,
  empty,
  max,
}: {
  control: ControlProps;
  name: string;
  find: Find;
  initial?: Choice[];
  placeholder: string;
  empty: string;
  max: number;
}) {
  const anchor = useComboboxAnchor();
  const [value, setValue] = useState<Choice[]>(initial);
  const { items, setQuery } = useChoices(find, value);
  return (
    <>
      <Combobox
        multiple
        items={items}
        value={value}
        filter={null}
        itemToStringLabel={label}
        isItemEqualToValue={same}
        onInputValueChange={setQuery}
        onValueChange={(next: Choice[]) => setValue(next.slice(0, max))}
      >
        <ComboboxChips ref={anchor} className="sm:max-w-md">
          <ComboboxValue>
            {(chosen: Choice[]) => (
              <>
                {chosen.map((c) => (
                  <ComboboxChip key={c.id} showRemove={false} className="pr-0">
                    {c.name}
                    {/* A remove button that names whom it removes, where shadcn's says nothing. */}
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-xs"
                      aria-label={`Remove ${c.name}`}
                      className="-ml-1 opacity-50 hover:opacity-100"
                      onClick={() => setValue((v) => v.filter((x) => x.id !== c.id))}
                    >
                      <XIcon aria-hidden />
                    </Button>
                  </ComboboxChip>
                ))}
                <ComboboxChipsInput {...control} placeholder={chosen.length > 0 ? "" : placeholder} />
              </>
            )}
          </ComboboxValue>
        </ComboboxChips>
        <ComboboxContent anchor={anchor}>
          <ComboboxEmpty>{empty}</ComboboxEmpty>
          <ComboboxList>
            {(c: Choice) => (
              <ComboboxItem key={c.id} value={c}>
                <span className="flex min-w-0 flex-col">
                  <span className="truncate">{c.name}</span>
                  <span className="truncate text-xs text-muted-foreground">{c.line}</span>
                </span>
              </ComboboxItem>
            )}
          </ComboboxList>
        </ComboboxContent>
      </Combobox>
      {value.map((c) => (
        <input key={c.id} type="hidden" name={name} value={c.id} />
      ))}
    </>
  );
}
