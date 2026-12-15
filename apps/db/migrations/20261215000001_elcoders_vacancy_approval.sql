-- Vacancy content is public only after a President approves an MD request.
ALTER TABLE public.elcoders_job_postings
  ADD COLUMN IF NOT EXISTS responsibilities jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS requirements jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN IF NOT EXISTS published_at timestamptz,
  ADD COLUMN IF NOT EXISTS closes_at timestamptz;

INSERT INTO storage.buckets(id,name,public,file_size_limit,allowed_mime_types)
VALUES('elcoders-resumes','elcoders-resumes',false,5242880,ARRAY['application/pdf'])
ON CONFLICT(id) DO UPDATE SET public=false,file_size_limit=5242880,allowed_mime_types=ARRAY['application/pdf'];

DROP TRIGGER IF EXISTS trg_president_elcoders_postings ON public.elcoders_job_postings;
CREATE TRIGGER trg_president_elcoders_postings AFTER INSERT OR UPDATE OR DELETE ON public.elcoders_job_postings
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();

CREATE OR REPLACE FUNCTION public.request_elcoders_posting_change(
  p_actor uuid, p_id uuid, p_action text, p_payload jsonb, p_reason text
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_request uuid;
BEGIN
  IF p_action NOT IN ('posting.post','posting.patch','posting.delete') THEN RAISE EXCEPTION 'invalid posting action'; END IF;
  IF char_length(btrim(coalesce(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN RAISE EXCEPTION 'reason required'; END IF;
  IF NOT EXISTS (
    SELECT 1 FROM public.user_roles r JOIN public.admin_profiles a ON a.user_id=r.user_id
    WHERE r.user_id=p_actor AND r.arm='elcoders' AND r.role='md_elcoders' AND r.status='active' AND a.mfa_verified=true
  ) THEN RAISE EXCEPTION 'MFA verified EL CODERS MD required'; END IF;
  IF p_action <> 'posting.post' AND NOT EXISTS (SELECT 1 FROM public.elcoders_job_postings WHERE id=p_id) THEN RAISE EXCEPTION 'posting not found'; END IF;
  IF p_action='posting.post' AND EXISTS (SELECT 1 FROM public.elcoders_job_postings WHERE id=p_id) THEN RAISE EXCEPTION 'posting id already exists'; END IF;
  INSERT INTO public.president_action_requests(arm,requested_by,action,entity_type,entity_id,payload,reason)
  VALUES('elcoders',p_actor,p_action,'elcoders_job_posting',p_id,coalesce(p_payload,'{}'::jsonb),btrim(p_reason)) RETURNING id INTO v_request;
  RETURN v_request;
END $$;
REVOKE ALL ON FUNCTION public.request_elcoders_posting_change(uuid,uuid,text,jsonb,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.request_elcoders_posting_change(uuid,uuid,text,jsonb,text) TO service_role;

CREATE OR REPLACE FUNCTION public.president_review_action_request(
  p_actor uuid,p_request uuid,p_decision text,p_reason text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_req public.president_action_requests%ROWTYPE; v_status text; v_payload jsonb;
BEGIN
  IF p_decision NOT IN ('approve','reject') OR char_length(btrim(COALESCE(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN
    RAISE EXCEPTION 'valid decision and review reason required';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified=true) THEN
    RAISE EXCEPTION 'verified President required';
  END IF;
  SELECT * INTO v_req FROM public.president_action_requests WHERE id=p_request AND status='pending' FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'pending action request not found'; END IF;
  IF p_decision='approve' THEN
    IF v_req.arm='elcoders' AND v_req.action='lead.status.update' AND v_req.entity_type='elcoders_lead' THEN
      v_status := v_req.payload->>'status';
      IF v_status NOT IN ('new','qualified','proposal','won','lost') THEN RAISE EXCEPTION 'invalid lead stage'; END IF;
      UPDATE public.elcoders_leads SET status=v_status,updated_at=now() WHERE id=v_req.entity_id;
      IF NOT FOUND THEN RAISE EXCEPTION 'lead no longer exists'; END IF;
    ELSIF v_req.arm='elcoders' AND v_req.entity_type='elcoders_job_posting' AND v_req.action IN ('posting.post','posting.patch','posting.delete') THEN
      IF v_req.action='posting.delete' THEN
        UPDATE public.elcoders_job_postings SET status='closed',updated_at=now(),closes_at=now() WHERE id=v_req.entity_id;
        IF NOT FOUND THEN RAISE EXCEPTION 'posting no longer exists'; END IF;
      ELSE
        v_payload:=v_req.payload;
        IF v_payload->>'title' IS NULL OR v_payload->>'slug' IS NULL OR v_payload->>'description' IS NULL OR v_payload->>'stack' IS NULL THEN RAISE EXCEPTION 'posting fields missing'; END IF;
        INSERT INTO public.elcoders_job_postings AS existing_posting(id,title,slug,description,stack,seniority,employment_type,location,remote_ok,openings,responsibilities,requirements,status,created_by,published_at)
        VALUES(v_req.entity_id,v_payload->>'title',v_payload->>'slug',v_payload->>'description',v_payload->>'stack',v_payload->>'seniority',v_payload->>'employment_type',v_payload->>'location',coalesce((v_payload->>'remote_ok')::boolean,true),coalesce((v_payload->>'openings')::integer,1),coalesce(v_payload->'responsibilities','[]'::jsonb),coalesce(v_payload->'requirements','[]'::jsonb),'open',v_req.requested_by,now())
        ON CONFLICT(id) DO UPDATE SET title=excluded.title,slug=excluded.slug,description=excluded.description,stack=excluded.stack,seniority=excluded.seniority,employment_type=excluded.employment_type,location=excluded.location,remote_ok=excluded.remote_ok,openings=excluded.openings,responsibilities=excluded.responsibilities,requirements=excluded.requirements,status='open',updated_at=now(),published_at=coalesce(existing_posting.published_at,now()),closes_at=NULL;
      END IF;
    ELSE RAISE EXCEPTION 'unsupported President action'; END IF;
  END IF;
  UPDATE public.president_action_requests SET status=CASE WHEN p_decision='approve' THEN 'approved' ELSE 'rejected' END,reviewed_by=p_actor,reviewed_at=now(),review_reason=btrim(p_reason) WHERE id=p_request;
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
    VALUES(p_actor,'president','president','action_request.'||p_decision,v_req.entity_type,v_req.entity_id,v_req.arm,jsonb_build_object('request_id',p_request,'action',v_req.action,'request_reason',v_req.reason,'review_reason',btrim(p_reason)),'success');
END $$;
