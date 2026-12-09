"use client";

import { useState } from "react";

import { NewSecret } from "@harbinger/ui/components/new-secret";
import { Button } from "@harbinger/ui/components/ui/button";

// children: what else they need to know, between the warning and the secret.
export default function NewSecretWithDetails() {
  const [shown, setShown] = useState(false);
  if (!shown) {
    return (
      <Button variant="outline" onClick={() => setShown(true)}>
        Create signing secret
      </Button>
    );
  }
  return (
    <div className="w-full max-w-lg">
      <NewSecret
        kind="signing secret"
        name="Record updates"
        secret="whsec_9Lk2mN8pQ4rS7tV1wX5yZ3aB6cD0eF"
        storeIn="your server's environment"
        onDone={() => setShown(false)}
      >
        <p>Use it to check that each request to your endpoint came from Harbinger.</p>
      </NewSecret>
    </div>
  );
}
