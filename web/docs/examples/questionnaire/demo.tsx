"use client";

import { useState } from "react";

import {
  Questionnaire,
  QuestionnaireActions,
  QuestionnaireChoice,
  QuestionnaireChoiceDescription,
  QuestionnaireChoices,
  QuestionnaireDescription,
  QuestionnaireItem,
  QuestionnaireNext,
  QuestionnairePrevious,
  QuestionnaireProgress,
  QuestionnaireSkip,
  QuestionnaireSubmit,
  QuestionnaireTitle,
} from "@harbinger/ui/components/ui/questionnaire";

// An assistant asking what it needs before it acts, a question at a time: one choice, then several.
export default function QuestionnaireDemo() {
  const [sent, setSent] = useState<string>();
  if (sent) {
    return <p className="text-muted-foreground">Sent: {sent}</p>;
  }
  return (
    <Questionnaire
      className="max-w-md"
      onSubmit={(event) => {
        event.preventDefault();
        const data = new FormData(event.currentTarget);
        setSent([...data.entries()].map(([k, v]) => `${k}=${v}`).join(", ") || "nothing chosen");
      }}
    >
      <QuestionnaireProgress />
      <QuestionnaireItem name="scope" required>
        <QuestionnaireTitle>Which records should the summary cover?</QuestionnaireTitle>
        <QuestionnaireDescription>Pick one.</QuestionnaireDescription>
        <QuestionnaireChoices>
          <QuestionnaireChoice value="open">
            Open records
            <QuestionnaireChoiceDescription>The 128 not yet done</QuestionnaireChoiceDescription>
          </QuestionnaireChoice>
          <QuestionnaireChoice value="week">This week&apos;s</QuestionnaireChoice>
          <QuestionnaireChoice value="all">Every record</QuestionnaireChoice>
        </QuestionnaireChoices>
      </QuestionnaireItem>
      <QuestionnaireItem name="include" multiple>
        <QuestionnaireTitle>What should it include?</QuestionnaireTitle>
        <QuestionnaireDescription>Pick any.</QuestionnaireDescription>
        <QuestionnaireChoices>
          <QuestionnaireChoice value="owners">Owners</QuestionnaireChoice>
          <QuestionnaireChoice value="due">Due dates</QuestionnaireChoice>
          <QuestionnaireChoice value="comments">Latest comments</QuestionnaireChoice>
        </QuestionnaireChoices>
      </QuestionnaireItem>
      <QuestionnaireActions>
        <QuestionnairePrevious />
        <QuestionnaireSkip />
        <QuestionnaireNext />
        <QuestionnaireSubmit />
      </QuestionnaireActions>
    </Questionnaire>
  );
}
