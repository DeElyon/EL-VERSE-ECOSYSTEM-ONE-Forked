CREATE TABLE IF NOT EXISTS public.email_otp_codes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email text NOT NULL CHECK (char_length(email) BETWEEN 3 AND 320),
  purpose text NOT NULL CHECK (purpose ~ '^[a-zA-Z0-9_-]+$'),
  code_hash text NOT NULL,
  expires_at timestamptz NOT NULL,
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 5),
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_email_otp_active
  ON public.email_otp_codes(email, purpose, created_at DESC)
  WHERE used_at IS NULL;

ALTER TABLE public.email_otp_codes ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.email_otp_codes FROM PUBLIC, anon, authenticated;
GRANT ALL ON public.email_otp_codes TO service_role;
