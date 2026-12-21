# President service

This service provides the President Handle's restricted authentication/session API, overview counts, ecosystem arm summaries, event history/SSE, recruitment review, agent controls, and promotion review endpoints. Only accounts provisioned with the `president` role can authenticate. The arm summary includes ELITES, ELCODERS, ELSPACE, ELACCESS, NEXEL, CRM, Business, Portal, Developer, and President scope.

## Configuration

Set `SUPABASE_URL`, `SUPABASE_ANON_KEY`, `SUPABASE_SERVICE_ROLE_KEY`, and `PRESIDENT_TOTP_ENCRYPTION_KEY` (base64 encoded 32-byte AES key). In production also set `PRESIDENT_ALLOWED_ORIGINS` to comma-separated exact origins and `ENVIRONMENT=production`. Never expose the service role or encryption key to the web app. `PORT` defaults to `10012`.

`president_accounts.totp_secret_ciphertext` stores `v1:` followed by base64 of `nonce || AES-256-GCM(secret)`. GCM additional authenticated data is the literal `president_accounts.totp_secret`. Provision accounts out of band and set `totp_verified` only after an enrollment flow has verified the code.

## Implemented routes

- `POST /v1/president/auth/login`, `POST /logout`, `POST /refresh`, `GET /me`
- `GET /v1/president/overview`, `/arms`
- `GET /v1/president/events/history`, `/events/stream` (SSE; one-second REST polling of the database buffer)
- `GET /v1/president/applications[/{id}]`, `POST /v1/president/applications/{id}/stage`, `/interviews`
- `GET /v1/president/hiring/applications`, `POST /v1/president/hiring/applications/{id}/stage`, `/hiring/requests[/{id}/approve|reject]`
- `GET /v1/president/agents`, `PATCH /v1/president/agents/{key}`, `GET /v1/president/agents/activity`
- `GET /v1/president/promotions`, `POST /v1/president/promotions/{id}/approve|reject`
- `GET /v1/president/elcoders/developer-applications`, `POST /v1/president/elcoders/developer-applications/{user}/approve|reject`
- `GET /v1/president/elcoders/action-requests`, `POST /v1/president/elcoders/action-requests/{id}/approve|reject`

Other console sections remain informational placeholders until their backend handlers are implemented.
