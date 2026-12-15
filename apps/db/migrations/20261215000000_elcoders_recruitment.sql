-- EL CODERS recruitment pipeline. Applicant records are private; public access
-- is mediated by the EL CODERS API using the service role.
CREATE TABLE IF NOT EXISTS public.elcoders_job_postings (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  title text NOT NULL,
  slug text NOT NULL UNIQUE,
  description text NOT NULL,
  stack text NOT NULL,
  seniority text NOT NULL CHECK (seniority IN ('junior','senior','lead','principal')),
  employment_type text NOT NULL DEFAULT 'full_time' CHECK (employment_type IN ('full_time','contract','part_time')),
  location text,
  remote_ok boolean NOT NULL DEFAULT true,
  salary_min numeric(12,2), salary_max numeric(12,2), currency text NOT NULL DEFAULT 'NGN',
  openings integer NOT NULL DEFAULT 1 CHECK (openings > 0),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','open','paused','closed')),
  created_by uuid REFERENCES auth.users(id),
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS public.elcoders_job_applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  job_posting_id uuid NOT NULL REFERENCES public.elcoders_job_postings(id),
  applicant_id uuid REFERENCES auth.users(id),
  full_name text NOT NULL, email text NOT NULL, phone text, country text, city text,
  primary_stack text NOT NULL, secondary_stacks text[] NOT NULL DEFAULT '{}',
  seniority_claimed text NOT NULL CHECK (seniority_claimed IN ('junior','mid','senior','lead','principal')),
  years_experience integer, github_url text, portfolio_url text, linkedin_url text,
  resume_url text NOT NULL, resume_text text,
  stage text NOT NULL DEFAULT 'applied' CHECK (stage IN ('applied','screening','initial_interview','technical_assessment','final_interview','offer','hired','offer_declined','rejected','withdrawn')),
  assigned_reviewer_id uuid REFERENCES auth.users(id), assigned_interviewer_id uuid REFERENCES auth.users(id),
  screening_score integer CHECK (screening_score BETWEEN 0 AND 100), technical_score integer CHECK (technical_score BETWEEN 0 AND 100),
  culture_fit_score integer CHECK (culture_fit_score BETWEEN 0 AND 100), overall_score integer CHECK (overall_score BETWEEN 0 AND 100),
  tracking_code text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_elcoders_applications_stage_created ON public.elcoders_job_applications(stage,created_at DESC);
CREATE INDEX IF NOT EXISTS idx_elcoders_applications_posting_stage ON public.elcoders_job_applications(job_posting_id,stage);

CREATE TABLE IF NOT EXISTS public.elcoders_job_application_stages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.elcoders_job_applications(id) ON DELETE CASCADE,
  from_stage text, to_stage text NOT NULL, changed_by uuid NOT NULL REFERENCES auth.users(id),
  changed_at timestamptz NOT NULL DEFAULT now(), notes text NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_elcoders_application_stages_history ON public.elcoders_job_application_stages(application_id,changed_at DESC);

CREATE TABLE IF NOT EXISTS public.elcoders_job_interviews (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.elcoders_job_applications(id) ON DELETE CASCADE,
  interview_type text NOT NULL CHECK (interview_type IN ('initial','technical','final')),
  scheduled_at timestamptz NOT NULL, duration_min integer NOT NULL DEFAULT 45 CHECK (duration_min BETWEEN 15 AND 240),
  meeting_url text, interviewer_id uuid NOT NULL REFERENCES auth.users(id), status text NOT NULL DEFAULT 'scheduled'
    CHECK (status IN ('scheduled','completed','cancelled','no_show')), notes text, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_elcoders_interviews_application ON public.elcoders_job_interviews(application_id,scheduled_at);

ALTER TABLE public.elcoders_job_postings ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.elcoders_job_applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.elcoders_job_application_stages ENABLE ROW LEVEL SECURITY;
ALTER TABLE public.elcoders_job_interviews ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.elcoders_job_postings,public.elcoders_job_applications,public.elcoders_job_application_stages,public.elcoders_job_interviews FROM anon,authenticated;
GRANT SELECT,INSERT,UPDATE ON public.elcoders_job_postings,public.elcoders_job_applications,public.elcoders_job_application_stages,public.elcoders_job_interviews TO service_role;

CREATE OR REPLACE FUNCTION public.president_move_elcoders_application(
  p_actor uuid,p_application uuid,p_stage text,p_reason text
) RETURNS public.elcoders_job_applications
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_app public.elcoders_job_applications%ROWTYPE;
BEGIN
  IF NOT EXISTS (SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified) THEN
    RAISE EXCEPTION 'active President account required';
  END IF;
  IF p_reason IS NULL OR char_length(btrim(p_reason)) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'decision reason required'; END IF;
  IF p_stage NOT IN ('applied','screening','initial_interview','technical_assessment','final_interview','offer','hired','offer_declined','rejected','withdrawn') THEN RAISE EXCEPTION 'invalid stage'; END IF;
  SELECT * INTO v_app FROM public.elcoders_job_applications WHERE id=p_application FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'application not found'; END IF;
  INSERT INTO public.elcoders_job_application_stages(application_id,from_stage,to_stage,changed_by,notes)
    VALUES(v_app.id,v_app.stage,p_stage,p_actor,btrim(p_reason));
  UPDATE public.elcoders_job_applications SET stage=p_stage,updated_at=now() WHERE id=v_app.id RETURNING * INTO v_app;
  RETURN v_app;
END $$;
REVOKE ALL ON FUNCTION public.president_move_elcoders_application(uuid,uuid,text,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.president_move_elcoders_application(uuid,uuid,text,text) TO service_role;

-- Include pipeline writes in the existing redacted President event stream.
DROP TRIGGER IF EXISTS trg_president_elcoders_applications ON public.elcoders_job_applications;
CREATE TRIGGER trg_president_elcoders_applications AFTER INSERT OR UPDATE OR DELETE ON public.elcoders_job_applications
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();
DROP TRIGGER IF EXISTS trg_president_elcoders_interviews ON public.elcoders_job_interviews;
CREATE TRIGGER trg_president_elcoders_interviews AFTER INSERT OR UPDATE OR DELETE ON public.elcoders_job_interviews
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();
