"use client";

import { type ReactNode, type RefObject, useEffect, useId } from "react";

import { Field, FieldDescription, FieldError, FieldLabel } from "@harbinger/ui/components/ui/field";

/** What a field's control is given: its id, what describes it, and whether it's invalid. Spread it on the control. */
export type ControlProps = {
  id: string;
  "aria-describedby"?: string;
  "aria-invalid"?: true;
};

/**
 * One field of a form: its label, its control, a hint and its error, wired together. The label names the control
 * (for/id), the hint and the error describe it (aria-describedby), so a screen reader reads them when it's focused,
 * and an error marks it invalid (aria-invalid), which is also what paints it. shadcn's Field lays it out; this is
 * the wiring it leaves to each form.
 */
export function FormField({
  id,
  label,
  aside,
  description,
  error,
  children,
}: {
  /** the control's id; one is made if it's left out */
  id?: string;
  label: ReactNode;
  /** beside the label, at the end of its row: a link such as "Forgot password?" */
  aside?: ReactNode;
  description?: ReactNode;
  error?: string;
  children: (control: ControlProps) => ReactNode;
}) {
  const made = useId();
  const controlId = id ?? made;
  const descriptionId = `${controlId}-description`;
  const errorId = `${controlId}-error`;
  const describedBy = [description ? descriptionId : "", error ? errorId : ""].filter(Boolean).join(" ");
  const invalid = Boolean(error);
  const labelElement = <FieldLabel htmlFor={controlId}>{label}</FieldLabel>;
  return (
    <Field data-invalid={invalid}>
      {aside ? (
        <div className="flex items-center gap-2">
          {labelElement}
          <div className="ms-auto">{aside}</div>
        </div>
      ) : (
        labelElement
      )}
      {children({
        id: controlId,
        "aria-describedby": describedBy || undefined,
        "aria-invalid": invalid || undefined,
      })}
      {description && <FieldDescription id={descriptionId}>{description}</FieldDescription>}
      <FieldError id={errorId}>{error}</FieldError>
    </Field>
  );
}

/**
 * After a failed submit, moves focus to the form's first invalid field, so someone on a keyboard or a screen reader
 * lands on the problem rather than on a button that seemingly did nothing. `result` is the action's answer: each new
 * one is a submit that's settled.
 */
export function useFocusFirstInvalid(form: RefObject<HTMLFormElement | null>, result: unknown) {
  useEffect(() => {
    form.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
  }, [form, result]);
}
