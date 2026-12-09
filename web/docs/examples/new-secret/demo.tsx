"use client";

import { useState } from "react";

import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Button } from "@harbinger/ui/components/ui/button";

// It appears in place of what made it, and takes focus as it does; "I've stored it" puts that back.
export default function NewSecretDemo() {
  const [shown, setShown] = useState(false);
  if (!shown) {
    return <Button onClick={() => setShown(true)}>Generate token</Button>;
  }
  return (
    <div className="w-full max-w-lg">
      <NewSecret
        kind="token"
        name="Deploy script"
        secret="hbt_3xQ9vR7mK2pL8nW4sT6yB1cD5fG0hJ"
        storeIn="a password manager or your CI's secrets"
        onDone={() => setShown(false)}
      />
    </div>
  );
}
