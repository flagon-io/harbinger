---
title: "0002. Images in Fly's registry, unsigned"
description: "Images are scanned and pushed to Fly's registry, deployed by digest, but neither signed nor attested."
kind: reference
owner: "@syntaqx"
---

Status: Accepted (2026-12-08)

## Context

The playbook builds each image once, pushes it to the organization's registry with SLSA provenance, signs it with
cosign (keyless), and verifies the signature before deploying it.

The `flagon-io` organization is on GitHub's free plan, and the repository is private. Private packages get 500 MB of
storage free there, and each web image is about 300 MB, so pushing every deploy to GitHub's registry would pass the
limit within days and start billing. Artifact attestations, GitHub's signed provenance, aren't available to private
repositories on that plan. A cosign signature is stored next to its image, and Fly's registry is the only one our
images would be in.

## Decision

Each image is built, scanned with Trivy (failing on any critical vulnerability with a fix) and pushed to the staging
app's own repository in Fly's registry in one job, beside the tests ([`.github/actions/image`](../../../.github/actions/image/action.yml)),
and deployed by the digest that job pushed once the tests pass ([`.github/actions/deploy`](../../../.github/actions/deploy/action.yml)).
There is no signature, no verification step and no provenance attestation.

## Consequences

- What's deployed is exactly what was scanned: the job that built and scanned the image pushes it only after the scan
  passes, the deploy runs it by the digest that job pushed, never by a tag, and the registry it's in accepts pushes
  only with that app's deploy token.
- Nothing proves later where an image came from. Someone holding an app's deploy token could push and deploy an image
  of their own, and nothing would stop it. The tokens are scoped to one app each and kept only in GitHub's secrets.
- The pipeline builds one image per app per deploy and keeps none centrally.

Revisit before production: sign with cosign and verify before deploying (in Fly's registry if it holds signatures, or
in GitHub's once the plan allows the storage), and add provenance once attestations are available.
