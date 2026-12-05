# Security

## Reporting

Report a vulnerability privately to the maintainers of this repository. Do not
open a public issue for an unfixed security bug.

## What this template already enforces

- Secrets come from the environment. Startup fails when one is missing or too
  short. There is no default signing key, API key or webhook secret.
- A demo token is minted by `cmd/minttoken`, which is a separate process. The
  API does not expose a token endpoint.
- HTTP hardening (security headers, body limit, request id, rate limit) wraps
  the whole Gin engine. Gin is not trusted to read proxy headers.
- Outbound HTTP uses a timeout, bounded retries and an SSRF guard, and only
  talks to an allow-listed set of rate hosts.
- Money is `decimal`, never `float64`.
- An order is readable and cancellable only by its owner. The check is in the
  use case. A foreign id is reported as not found.
- Idempotency keys are scoped by caller and operation. A different body with
  the same key is a conflict. A rolled-back attempt leaves no row.
- The outbox publishes after commit and fences completion with the claim token.
  Consumers dedupe on the event id.
- The container runs as nonroot on a distroless image. The build does not copy
  `.env` or any secret.

## Local MySQL

`docker-compose.yml` allows an empty root password so a laptop can boot a
database. Do not use that compose file as a production database.
