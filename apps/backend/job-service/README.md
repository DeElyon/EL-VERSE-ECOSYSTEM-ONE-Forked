# Ecosystem Careers API

Shared career postings and applicant tracking API for EL ACCESS, ELITES, EL SPACE, and NEXEL.

## Start locally

Copy `.env.example` to `.env`, provide the Supabase project URL, anon key, service role key, and
allowed browser origins, then run:

```sh
go run ./cmd
```

The service listens on port `10015` by default. Never expose the service role key to a browser. Apply
`apps/db/migrations/20261215000002_ecosystem_recruitment.sql` before starting the service.

## Access model

- Public routes list open roles, accept applications, store private PDF resumes, and return a
  minimized status projection by tracking code.
- Vacancy creation, updates, and closure requests require an active arm MD role with verified MFA.
  Requests remain pending until the President approves them in President Handle.
- Application stage moves require the same arm MD+MFA and are checked against the allowed transition
  graph in the database RPC. President overrides are separately audited.
- Resume files are stored in the private `ecosystem-resumes` bucket. Direct anonymous storage reads
  are not granted.
- Recruitment writes check the global and per-arm kill switches and fail closed when switch state
  cannot be read.
- Credentialed browser traffic is restricted by `ALLOWED_ORIGINS`; set this to the exact production
  origins for the four arm sites.

## Endpoints

| Endpoint | Access |
| --- | --- |
| `GET /v1/{arm}/careers/status` | Public; indicates whether applications are open |
| `GET /v1/{arm}/careers/postings` | Public; open roles only |
| `GET /v1/{arm}/careers/postings/{slug}` | Public; one open role |
| `POST /v1/{arm}/careers/resumes` | Public upload; PDF only, max 5 MB |
| `POST /v1/{arm}/careers/apply` | Public application submit |
| `GET /v1/{arm}/careers/status/{trackingCode}` | Public minimized status lookup |
| `POST/PATCH/DELETE /v1/{arm}/admin/careers/postings[/{id}]` | Arm MD+MFA; submits President approval request |
| `GET /v1/{arm}/admin/careers/applications` | Arm MD+MFA |
| `POST /v1/{arm}/admin/careers/applications/{id}/stage` | Arm MD+MFA; audited valid transition |

`{arm}` is one of `elaccess`, `elites`, `elspace`, or `nexel`.
