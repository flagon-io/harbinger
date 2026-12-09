"use client";

import {
  Questionnaire,
  QuestionnaireActions,
  QuestionnaireError,
  QuestionnaireInput,
  QuestionnaireItem,
  QuestionnaireSubmit,
  QuestionnaireTitle,
} from "@harbinger/ui/components/ui/questionnaire";

// A free answer instead of choices, with its error under it when it's required and left empty.
export default function QuestionnaireWithInput() {
  return (
    <Questionnaire className="max-w-md" onSubmit={(event) => event.preventDefault()}>
      <QuestionnaireItem name="title" required>
        <QuestionnaireTitle>What should the new record be called?</QuestionnaireTitle>
        <QuestionnaireInput placeholder="Supplier onboarding" />
        <QuestionnaireError>Give it a name.</QuestionnaireError>
      </QuestionnaireItem>
      <QuestionnaireActions>
        <QuestionnaireSubmit>Create record</QuestionnaireSubmit>
      </QuestionnaireActions>
    </Questionnaire>
  );
}
