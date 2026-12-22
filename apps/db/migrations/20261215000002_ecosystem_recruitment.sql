-- Shared careers pipeline for EL ACCESS, ELITES, EL SPACE and NEXEL.
-- All mutations go through the recruitment service using the service role.
ALTER TABLE public.president_action_requests DROP CONSTRAINT IF EXISTS president_action_requests_arm_check;
ALTER TABLE public.president_action_requests ADD CONSTRAINT president_action_requests_arm_check
  CHECK (arm IN ('elcoders','elaccess','elites','elspace','nexel'));

CREATE TABLE IF NOT EXISTS public.ecosystem_job_postings (
  id uuid PRIMARY KEY,
  arm text NOT NULL CHECK (arm IN ('elaccess','elites','elspace','nexel')),
  title text NOT NULL, slug text NOT NULL, description text NOT NULL,
  responsibilities jsonb NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(responsibilities)='array'),
  requirements jsonb NOT NULL DEFAULT '[]'::jsonb CHECK(jsonb_typeof(requirements)='array'),
  stack text NOT NULL DEFAULT '', seniority text NOT NULL CHECK(seniority IN ('intern','junior','mid','senior','lead','principal')),
  employment_type text NOT NULL DEFAULT 'full_time' CHECK(employment_type IN ('full_time','contract','part_time','internship')),
  location text, remote_ok boolean NOT NULL DEFAULT true,
  salary_min numeric(12,2), salary_max numeric(12,2), currency text NOT NULL DEFAULT 'NGN',
  openings integer NOT NULL DEFAULT 1 CHECK(openings BETWEEN 1 AND 100),
  hiring_manager uuid REFERENCES auth.users(id),
  status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','open','paused','closed')),
  published_at timestamptz, closes_at timestamptz,
  created_by uuid NOT NULL REFERENCES auth.users(id), created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(arm,slug), CHECK(salary_min IS NULL OR salary_max IS NULL OR salary_max>=salary_min)
);
CREATE INDEX IF NOT EXISTS idx_ecosystem_jobs_public ON public.ecosystem_job_postings(arm,status,published_at DESC);

INSERT INTO public.kill_switches(key,scope,arm,active,reason)
VALUES ('elaccess_recruitment','arm','elaccess',false,'Pause EL ACCESS career applications and posting changes'),
       ('elites_recruitment','arm','elites',false,'Pause ELITES career applications and posting changes'),
       ('elspace_recruitment','arm','elspace',false,'Pause EL SPACE career applications and posting changes'),
       ('nexel_recruitment','arm','nexel',false,'Pause NEXEL career applications and posting changes')
ON CONFLICT(key) DO NOTHING;

CREATE TABLE IF NOT EXISTS public.ecosystem_job_applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), arm text NOT NULL CHECK(arm IN ('elaccess','elites','elspace','nexel')),
  job_posting_id uuid NOT NULL REFERENCES public.ecosystem_job_postings(id), applicant_id uuid REFERENCES auth.users(id),
  full_name text NOT NULL, email text NOT NULL, phone text, country text, city text,
  primary_stack text NOT NULL DEFAULT '', seniority_claimed text NOT NULL CHECK(seniority_claimed IN ('intern','junior','mid','senior','lead','principal')),
  years_experience integer CHECK(years_experience IS NULL OR years_experience BETWEEN 0 AND 60),
  github_url text, portfolio_url text, linkedin_url text, resume_key text NOT NULL, application_letter_key text, resume_text text,
  cover_letter_text text, salary_expectation numeric(12,2), salary_currency text NOT NULL DEFAULT 'NGN',
  stage text NOT NULL DEFAULT 'applied' CHECK(stage IN ('applied','screening','initial_interview','technical_assessment','final_interview','offer','hired','offer_declined','rejected','withdrawn')),
  assigned_reviewer_id uuid REFERENCES auth.users(id), assigned_interviewer_id uuid REFERENCES auth.users(id),
  screening_score integer CHECK(screening_score BETWEEN 0 AND 100), technical_score integer CHECK(technical_score BETWEEN 0 AND 100),
  culture_fit_score integer CHECK(culture_fit_score BETWEEN 0 AND 100), overall_score integer CHECK(overall_score BETWEEN 0 AND 100),
  tracking_code text NOT NULL UNIQUE, stage_changed_at timestamptz NOT NULL DEFAULT now(), stage_changed_by uuid REFERENCES auth.users(id),
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_ecosystem_apps_pipeline ON public.ecosystem_job_applications(arm,stage,created_at DESC);
CREATE INDEX IF NOT EXISTS idx_ecosystem_apps_job ON public.ecosystem_job_applications(job_posting_id,stage);

CREATE TABLE IF NOT EXISTS public.ecosystem_job_application_stages (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.ecosystem_job_applications(id) ON DELETE CASCADE,
  from_stage text, to_stage text NOT NULL, changed_by uuid NOT NULL REFERENCES auth.users(id), changed_at timestamptz NOT NULL DEFAULT now(), notes text NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ecosystem_stage_history ON public.ecosystem_job_application_stages(application_id,changed_at DESC);
CREATE TABLE IF NOT EXISTS public.ecosystem_job_interviews (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.ecosystem_job_applications(id) ON DELETE CASCADE,
  interview_type text NOT NULL CHECK(interview_type IN ('initial','technical','final')), scheduled_at timestamptz NOT NULL,
  duration_min integer NOT NULL DEFAULT 45 CHECK(duration_min BETWEEN 15 AND 240), meeting_url text,
  interviewer_id uuid NOT NULL REFERENCES auth.users(id), status text NOT NULL DEFAULT 'scheduled' CHECK(status IN ('scheduled','completed','cancelled','no_show')),
  notes text, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.ecosystem_job_application_notes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.ecosystem_job_applications(id) ON DELETE CASCADE,
  author_id uuid NOT NULL REFERENCES auth.users(id), note text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);

DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['ecosystem_job_postings','ecosystem_job_applications','ecosystem_job_application_stages','ecosystem_job_interviews','ecosystem_job_application_notes'] LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY',t);
    EXECUTE format('REVOKE ALL ON public.%I FROM PUBLIC,anon,authenticated',t);
    EXECUTE format('GRANT SELECT,INSERT,UPDATE,DELETE ON public.%I TO service_role',t);
  END LOOP;
END $$;

INSERT INTO storage.buckets(id,name,public,file_size_limit,allowed_mime_types)
VALUES('ecosystem-resumes','ecosystem-resumes',false,5242880,ARRAY['application/pdf'])
ON CONFLICT(id) DO UPDATE SET public=false,file_size_limit=5242880,allowed_mime_types=ARRAY['application/pdf'];

CREATE OR REPLACE FUNCTION public.request_ecosystem_job_change(
  p_actor uuid,p_arm text,p_id uuid,p_action text,p_payload jsonb,p_reason text
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_request uuid;
BEGIN
  IF p_arm NOT IN ('elaccess','elites','elspace','nexel') OR p_action NOT IN ('create','update','close') THEN RAISE EXCEPTION 'invalid career change'; END IF;
  IF char_length(btrim(coalesce(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'decision reason required'; END IF;
  IF NOT EXISTS(SELECT 1 FROM public.user_roles r JOIN public.admin_profiles a ON a.user_id=r.user_id WHERE r.user_id=p_actor AND r.arm=p_arm AND r.role='md_'||p_arm AND r.status='active' AND a.mfa_verified) THEN RAISE EXCEPTION 'MFA verified arm MD required'; END IF;
  IF p_action='create' AND EXISTS(SELECT 1 FROM public.ecosystem_job_postings WHERE id=p_id) THEN RAISE EXCEPTION 'posting already exists'; END IF;
  IF p_action<>'create' AND NOT EXISTS(SELECT 1 FROM public.ecosystem_job_postings WHERE id=p_id AND arm=p_arm) THEN RAISE EXCEPTION 'posting not found'; END IF;
  INSERT INTO public.president_action_requests(arm,requested_by,action,entity_type,entity_id,payload,reason)
  VALUES(p_arm,p_actor,'career_posting_'||p_action,'ecosystem_job_posting',p_id,coalesce(p_payload,'{}'::jsonb),btrim(p_reason)) RETURNING id INTO v_request;
  RETURN v_request;
END $$;
REVOKE ALL ON FUNCTION public.request_ecosystem_job_change(uuid,text,uuid,text,jsonb,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.request_ecosystem_job_change(uuid,text,uuid,text,jsonb,text) TO service_role;

CREATE OR REPLACE FUNCTION public.move_ecosystem_application(
  p_actor uuid,p_arm text,p_application uuid,p_stage text,p_reason text,p_president_override boolean DEFAULT false
) RETURNS public.ecosystem_job_applications LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_app public.ecosystem_job_applications%ROWTYPE; v_allowed text[]; v_from text;
BEGIN
  IF p_president_override THEN
    IF NOT EXISTS(SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified) THEN RAISE EXCEPTION 'verified President required'; END IF;
  ELSIF NOT EXISTS(SELECT 1 FROM public.user_roles r JOIN public.admin_profiles a ON a.user_id=r.user_id WHERE r.user_id=p_actor AND r.arm=p_arm AND r.role='md_'||p_arm AND r.status='active' AND a.mfa_verified) THEN
    RAISE EXCEPTION 'MFA verified arm MD required';
  END IF;
  IF char_length(btrim(coalesce(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'stage reason required'; END IF;
  SELECT * INTO v_app FROM public.ecosystem_job_applications WHERE id=p_application AND arm=p_arm FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'application not found'; END IF;
  v_from:=v_app.stage;
  v_allowed := CASE v_app.stage
    WHEN 'applied' THEN ARRAY['screening','rejected']
    WHEN 'screening' THEN ARRAY['initial_interview','rejected']
    WHEN 'initial_interview' THEN ARRAY['technical_assessment','rejected']
    WHEN 'technical_assessment' THEN ARRAY['final_interview','rejected']
    WHEN 'final_interview' THEN ARRAY['offer','rejected']
    WHEN 'offer' THEN ARRAY['hired','offer_declined','rejected']
    ELSE ARRAY[]::text[] END;
  IF NOT p_president_override AND NOT p_stage=ANY(v_allowed) THEN RAISE EXCEPTION 'invalid stage transition'; END IF;
  INSERT INTO public.ecosystem_job_application_stages(application_id,from_stage,to_stage,changed_by,notes)
    VALUES(v_app.id,v_app.stage,p_stage,p_actor,btrim(p_reason));
  UPDATE public.ecosystem_job_applications SET stage=p_stage,stage_changed_at=now(),stage_changed_by=p_actor,updated_at=now() WHERE id=v_app.id RETURNING * INTO v_app;
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
    VALUES(p_actor,CASE WHEN p_president_override THEN 'president' ELSE 'md_'||p_arm END,p_arm,'career.application.stage','ecosystem_job_application',v_app.id,p_arm,jsonb_build_object('from',v_from,'to',p_stage,'reason',p_reason),'success');
  RETURN v_app;
END $$;
REVOKE ALL ON FUNCTION public.move_ecosystem_application(uuid,text,uuid,text,text,boolean) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.move_ecosystem_application(uuid,text,uuid,text,text,boolean) TO service_role;

CREATE OR REPLACE FUNCTION public.broadcast_ecosystem_recruitment() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_row jsonb; v_id uuid; v_arm text; v_action text:=lower(TG_OP);
BEGIN
  v_row:=CASE WHEN TG_OP='DELETE' THEN to_jsonb(OLD) ELSE to_jsonb(NEW) END;
  v_id:=NULLIF(v_row->>'id','')::uuid;
  v_arm:=coalesce(v_row->>'arm',(SELECT a.arm FROM public.ecosystem_job_applications a WHERE a.id=coalesce((v_row->>'application_id')::uuid,(v_row->>'id')::uuid)));
  IF v_arm IS NULL THEN RETURN NULL; END IF;
  INSERT INTO public.president_event_stream(arm,table_name,action,entity_id,payload)
    VALUES(v_arm,TG_TABLE_NAME,v_action,v_id,jsonb_build_object('redacted',true));
  PERFORM realtime.send(jsonb_build_object('arm',v_arm,'table',TG_TABLE_NAME,'action',v_action,'entity_id',v_id),'mutation',v_arm||':events',true);
  PERFORM realtime.send(jsonb_build_object('arm',v_arm,'table',TG_TABLE_NAME,'action',v_action,'entity_id',v_id),'mutation','president:events',true);
  IF TG_OP='DELETE' THEN RETURN OLD; END IF; RETURN NEW;
END $$;
REVOKE ALL ON FUNCTION public.broadcast_ecosystem_recruitment() FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.broadcast_ecosystem_recruitment() TO service_role;
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['ecosystem_job_postings','ecosystem_job_applications','ecosystem_job_application_stages','ecosystem_job_interviews','ecosystem_job_application_notes'] LOOP
    EXECUTE format('DROP TRIGGER IF EXISTS trg_ecosystem_recruitment_events ON public.%I',t);
    EXECUTE format('CREATE TRIGGER trg_ecosystem_recruitment_events AFTER INSERT OR UPDATE OR DELETE ON public.%I FOR EACH ROW EXECUTE FUNCTION public.broadcast_ecosystem_recruitment()',t);
  END LOOP;
END $$;

-- Extend the existing President approval transaction with the shared job board.
CREATE OR REPLACE FUNCTION public.president_review_action_request(
  p_actor uuid,p_request uuid,p_decision text,p_reason text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_req public.president_action_requests%ROWTYPE; v_status text; v_arm text; v_payload jsonb;
BEGIN
  IF p_decision NOT IN ('approve','reject') OR char_length(btrim(COALESCE(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'valid decision and review reason required'; END IF;
  IF NOT EXISTS (SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified=true) THEN RAISE EXCEPTION 'verified President required'; END IF;
  SELECT * INTO v_req FROM public.president_action_requests WHERE id=p_request AND status='pending' FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'pending action request not found'; END IF;
  IF p_decision='approve' THEN
    IF v_req.arm='elcoders' AND v_req.action='lead.status.update' AND v_req.entity_type='elcoders_lead' THEN
      v_status:=v_req.payload->>'status';
      IF v_status NOT IN ('new','qualified','proposal','won','lost') THEN RAISE EXCEPTION 'invalid lead stage'; END IF;
      UPDATE public.elcoders_leads SET status=v_status,updated_at=now() WHERE id=v_req.entity_id;
      IF NOT FOUND THEN RAISE EXCEPTION 'lead no longer exists'; END IF;
    ELSIF v_req.arm='elcoders' AND v_req.entity_type='elcoders_job_posting' AND v_req.action IN ('posting.post','posting.patch','posting.delete') THEN
      IF v_req.action='posting.delete' THEN
        UPDATE public.elcoders_job_postings SET status='closed',updated_at=now(),closes_at=now() WHERE id=v_req.entity_id;
        IF NOT FOUND THEN RAISE EXCEPTION 'posting no longer exists'; END IF;
      ELSE
        v_payload:=v_req.payload;
        INSERT INTO public.elcoders_job_postings AS existing_coder_posting(id,title,slug,description,stack,seniority,employment_type,location,remote_ok,openings,responsibilities,requirements,status,created_by,published_at)
        VALUES(v_req.entity_id,v_payload->>'title',v_payload->>'slug',v_payload->>'description',v_payload->>'stack',v_payload->>'seniority',v_payload->>'employment_type',v_payload->>'location',coalesce((v_payload->>'remote_ok')::boolean,true),coalesce((v_payload->>'openings')::integer,1),coalesce(v_payload->'responsibilities','[]'::jsonb),coalesce(v_payload->'requirements','[]'::jsonb),'open',v_req.requested_by,now())
        ON CONFLICT(id) DO UPDATE SET title=excluded.title,slug=excluded.slug,description=excluded.description,stack=excluded.stack,seniority=excluded.seniority,employment_type=excluded.employment_type,location=excluded.location,remote_ok=excluded.remote_ok,openings=excluded.openings,responsibilities=excluded.responsibilities,requirements=excluded.requirements,status='open',updated_at=now(),published_at=coalesce(existing_coder_posting.published_at,now()),closes_at=NULL;
      END IF;
    ELSIF v_req.arm IN ('elaccess','elites','elspace','nexel') AND v_req.entity_type='ecosystem_job_posting' AND v_req.action IN ('career_posting_create','career_posting_update','career_posting_close') THEN
      v_arm:=v_req.arm;v_payload:=v_req.payload;
      IF v_req.action='career_posting_close' THEN
        UPDATE public.ecosystem_job_postings SET status='closed',closes_at=now(),updated_at=now() WHERE id=v_req.entity_id AND arm=v_arm;
        IF NOT FOUND THEN RAISE EXCEPTION 'career posting no longer exists'; END IF;
      ELSE
        IF v_payload->>'title' IS NULL OR v_payload->>'slug' IS NULL OR v_payload->>'description' IS NULL THEN RAISE EXCEPTION 'career posting fields missing'; END IF;
        INSERT INTO public.ecosystem_job_postings AS existing(id,arm,title,slug,description,responsibilities,requirements,stack,seniority,employment_type,location,remote_ok,salary_min,salary_max,currency,openings,hiring_manager,status,published_at,created_by)
        VALUES(v_req.entity_id,v_arm,v_payload->>'title',v_payload->>'slug',v_payload->>'description',coalesce(v_payload->'responsibilities','[]'::jsonb),coalesce(v_payload->'requirements','[]'::jsonb),coalesce(v_payload->>'stack',''),v_payload->>'seniority',coalesce(v_payload->>'employment_type','full_time'),v_payload->>'location',coalesce((v_payload->>'remote_ok')::boolean,true),nullif(v_payload->>'salary_min','')::numeric,nullif(v_payload->>'salary_max','')::numeric,coalesce(v_payload->>'currency','NGN'),coalesce((v_payload->>'openings')::integer,1),nullif(v_payload->>'hiring_manager','')::uuid,'open',now(),v_req.requested_by)
        ON CONFLICT(id) DO UPDATE SET title=excluded.title,slug=excluded.slug,description=excluded.description,responsibilities=excluded.responsibilities,requirements=excluded.requirements,stack=excluded.stack,seniority=excluded.seniority,employment_type=excluded.employment_type,location=excluded.location,remote_ok=excluded.remote_ok,salary_min=excluded.salary_min,salary_max=excluded.salary_max,currency=excluded.currency,openings=excluded.openings,hiring_manager=excluded.hiring_manager,status='open',updated_at=now(),published_at=coalesce(existing.published_at,now()),closes_at=NULL;
      END IF;
    ELSE RAISE EXCEPTION 'unsupported President action'; END IF;
  END IF;
  UPDATE public.president_action_requests SET status=CASE WHEN p_decision='approve' THEN 'approved' ELSE 'rejected' END,reviewed_by=p_actor,reviewed_at=now(),review_reason=btrim(p_reason) WHERE id=p_request;
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
    VALUES(p_actor,'president','president','action_request.'||p_decision,v_req.entity_type,v_req.entity_id,v_req.arm,jsonb_build_object('request_id',p_request,'action',v_req.action,'request_reason',v_req.reason,'review_reason',btrim(p_reason)),'success');
END $$;
REVOKE ALL ON FUNCTION public.president_review_action_request(uuid,uuid,text,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.president_review_action_request(uuid,uuid,text,text) TO service_role;

INSERT INTO public.ai_agent_config(agent_key,display_name,arm_scope,model,system_prompt,tools_enabled,status,daily_token_budget)
VALUES
 ('menato','Menato','elites','gpt-4o','You are Menato, the ELITES mentor. Guide learners with warm, Socratic coaching and practical next steps.',ARRAY['search_courses','enroll_course'],'active',1000000),
 ('spectre','Spectre','elspace','gpt-4o','You are Spectre, the EL SPACE business agent. Match freelancers and help scope projects clearly.',ARRAY['find_freelancers'],'active',1000000),
 ('nelly','Nelly','nexel','gpt-4o-mini','You are Nelly, the NEXEL moderation agent. Be neutral, fair and transparent.',ARRAY['moderate_content'],'active',1000000),
 ('elly','Elly','elcoders','gpt-4o-mini','You are Elly, the general EL VERSE assistant. Be helpful, clear and honest.',ARRAY['review_code','create_support_ticket'],'active',1000000)
ON CONFLICT(agent_key) DO NOTHING;

ALTER TABLE public.ai_agent_config ADD COLUMN IF NOT EXISTS tokens_reset_at timestamptz NOT NULL DEFAULT date_trunc('day', now());

CREATE OR REPLACE FUNCTION public.record_ai_agent_usage(p_agent text,p_tokens bigint) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  IF p_tokens < 0 OR p_tokens > 10000000 THEN RAISE EXCEPTION 'invalid token usage'; END IF;
  UPDATE public.ai_agent_config
    SET tokens_used_today=CASE WHEN tokens_reset_at < date_trunc('day',now()) THEN p_tokens ELSE tokens_used_today+p_tokens END,
        tokens_reset_at=CASE WHEN tokens_reset_at < date_trunc('day',now()) THEN date_trunc('day',now()) ELSE tokens_reset_at END,
        updated_at=now()
    WHERE agent_key=p_agent;
  IF NOT FOUND THEN RAISE EXCEPTION 'agent configuration not found'; END IF;
END $$;
REVOKE ALL ON FUNCTION public.record_ai_agent_usage(text,bigint) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.record_ai_agent_usage(text,bigint) TO service_role;

CREATE OR REPLACE FUNCTION public.president_update_agent_config(
  p_actor uuid,p_agent text,p_status text,p_model text,p_budget bigint,p_tools_enabled text[],p_tools_disabled text[],p_reason text
) RETURNS public.ai_agent_config LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_agent public.ai_agent_config%ROWTYPE;
BEGIN
  IF NOT EXISTS(SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified) THEN RAISE EXCEPTION 'verified President required'; END IF;
  IF p_status NOT IN ('active','paused') OR p_model !~ '^[A-Za-z0-9._-]{2,80}$' OR p_budget NOT BETWEEN 0 AND 1000000000 OR char_length(btrim(coalesce(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'invalid agent control values'; END IF;
  UPDATE public.ai_agent_config SET status=p_status,model=p_model,daily_token_budget=p_budget,tools_enabled=coalesce(p_tools_enabled,'{}'),tools_disabled=coalesce(p_tools_disabled,'{}'),updated_by=p_actor,updated_at=now()
   WHERE agent_key=p_agent RETURNING * INTO v_agent;
  IF NOT FOUND THEN RAISE EXCEPTION 'agent configuration not found'; END IF;
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
   VALUES(p_actor,'president','president','agent.config.update','ai_agent_config',v_agent.id,'president',jsonb_build_object('agent_key',p_agent,'status',p_status,'model',p_model,'daily_token_budget',p_budget,'reason',btrim(p_reason)),'success');
  RETURN v_agent;
END $$;
REVOKE ALL ON FUNCTION public.president_update_agent_config(uuid,text,text,text,bigint,text[],text[],text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.president_update_agent_config(uuid,text,text,text,bigint,text[],text[],text) TO service_role;
