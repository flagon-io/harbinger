"use client";

import { type FormEvent, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";

// The form that makes a token, replaced by the token once it's made. Focus moves to it, since the form and its
// button are gone; "I've stored it" brings the form back.
export default function NewSecretCreateToken() {
  const [token, setToken] = useState<{ name: string; secret: string }>();
  const [name, setName] = useState("Nightly export");

  function create(e: FormEvent) {
    e.preventDefault();
    setToken({
      name,
      secret: `hbt_${Math.random().toString(36).slice(2, 14)}${Math.random().toString(36).slice(2, 14)}`,
    });
  }

  return (
    <div className="w-full max-w-lg">
      {token ? (
        <NewSecret
          kind="token"
          name={token.name}
          secret={token.secret}
          storeIn="a password manager or your CI's secrets"
          onDone={() => setToken(undefined)}
        />
      ) : (
        <form className="flex flex-col gap-6" onSubmit={create}>
          <FormField label="Name" description="What it's for, so you know what stops if you revoke it.">
            {(control) => <Input {...control} value={name} onChange={(e) => setName(e.target.value)} required />}
          </FormField>
          <div className="flex justify-end border-t pt-6">
            <Button type="submit">Generate token</Button>
          </div>
        </form>
      )}
    </div>
  );
}
