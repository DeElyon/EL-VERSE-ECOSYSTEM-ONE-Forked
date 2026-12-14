-- ELCODERS permission catalog, project ownership checks, and safe deliverable
-- submission. Authenticated reads still pass through RLS; trusted API writes
-- call these SECURITY DEFINER functions after validating the Supabase session.

-- Clear this policy up front so rerunning this migration after a partial
-- application cannot fail when the policy is recreated below.
DROP POLICY IF EXISTS elcoders_projects_read_authorized
  ON public.elcoders_projects;

CREATE TABLE IF NOT EXISTS public.elcoders_role_permissions (
  role text NOT NULL CHECK (role IN ('md_elcoders','developer_senior','developer_junior','client','support_elcoders')),
  permission text NOT NULL,
  PRIMARY KEY (role, permission)
);
ALTER TABLE public.elcoders_role_permissions ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.elcoders_role_permissions FROM anon, authenticated;
GRANT SELECT ON public.elcoders_role_permissions TO service_role;

INSERT INTO public.elcoders_role_permissions(role,permission) VALUES
 ('md_elcoders','*'),
 ('developer_senior','public.catalog.read'),('developer_senior','auth.me.read'),('developer_senior','project.read'),('developer_senior','project.assign_developer'),('developer_senior','deliverable.read'),('developer_senior','deliverable.submit'),('developer_senior','milestone.read'),('developer_senior','time.start'),('developer_senior','time.stop'),('developer_senior','time.read'),('developer_senior','time.edit'),('developer_senior','payout.read'),('developer_senior','payout.request'),('developer_senior','message.read'),('developer_senior','message.send'),('developer_senior','file.upload'),('developer_senior','file.download'),('developer_senior','support.tickets.create'),('developer_senior','support.tickets.reply'),('developer_senior','support.tickets.escalate'),
 ('developer_junior','public.catalog.read'),('developer_junior','auth.me.read'),('developer_junior','project.read'),('developer_junior','deliverable.read'),('developer_junior','deliverable.submit'),('developer_junior','milestone.read'),('developer_junior','time.start'),('developer_junior','time.stop'),('developer_junior','time.read'),('developer_junior','time.edit'),('developer_junior','payout.read'),('developer_junior','payout.request'),('developer_junior','message.read'),('developer_junior','message.send'),('developer_junior','file.upload'),('developer_junior','file.download'),('developer_junior','support.tickets.create'),('developer_junior','support.tickets.reply'),('developer_junior','support.tickets.escalate'),
 ('client','public.catalog.read'),('client','auth.me.read'),('client','client.dashboard.read'),('client','client.projects.read'),('client','client.invoices.read'),('client','client.invoices.pay'),('client','client.documents.read'),('client','client.settings.update'),('client','project.read'),('client','project.cancel'),('client','deliverable.read'),('client','deliverable.approve'),('client','deliverable.request_changes'),('client','milestone.read'),('client','milestone.approve'),('client','invoice.read'),('client','payment.read'),('client','time.read'),('client','message.read'),('client','message.send'),('client','file.upload'),('client','file.download'),('client','support.tickets.create'),('client','support.tickets.reply'),('client','admin.disputes.read'),
 ('support_elcoders','public.catalog.read'),('support_elcoders','auth.me.read'),('support_elcoders','client.projects.read'),('support_elcoders','client.invoices.read'),('support_elcoders','client.documents.read'),('support_elcoders','project.read'),('support_elcoders','deliverable.read'),('support_elcoders','milestone.read'),('support_elcoders','invoice.read'),('support_elcoders','payment.read'),('support_elcoders','time.read'),('support_elcoders','message.read'),('support_elcoders','message.send'),('support_elcoders','file.download'),('support_elcoders','admin.disputes.read'),('support_elcoders','admin.disputes.resolve'),('support_elcoders','admin.audit.read'),('support_elcoders','support.tickets.read'),('support_elcoders','support.tickets.create'),('support_elcoders','support.tickets.reply'),('support_elcoders','support.tickets.assign'),('support_elcoders','support.tickets.escalate'),('support_elcoders','support.tickets.resolve'),('support_elcoders','support.sla.read')
ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION public.elcoders_can_access(p_user uuid,p_permission text,p_project uuid DEFAULT NULL)
RETURNS boolean LANGUAGE sql STABLE SECURITY DEFINER SET search_path = '' AS $$
  SELECT CASE WHEN auth.uid() IS NOT NULL AND auth.uid()<>p_user THEN false ELSE EXISTS (
    SELECT 1 FROM public.user_roles ur
    JOIN public.elcoders_role_permissions rp ON rp.role=ur.role
    WHERE ur.user_id=p_user AND ur.arm='elcoders' AND ur.status='active'
      AND (rp.permission=p_permission OR rp.permission='*')
      AND (ur.role<>'md_elcoders' OR EXISTS (
        SELECT 1 FROM public.admin_profiles ap WHERE ap.user_id=p_user AND ap.mfa_verified=true
      ))
      AND (p_project IS NULL OR ur.role='md_elcoders' OR EXISTS (
        SELECT 1 FROM public.elcoders_projects p WHERE p.id=p_project AND
          ((ur.role='client' AND p.client_id=p_user) OR
           (ur.role IN ('developer_senior','developer_junior') AND p_user IN (p.developer_id,p.senior_dev_id)) OR
           (ur.role='support_elcoders'))
      ))
      AND NOT (ur.role='developer_junior' AND p_permission='project.assign_developer')
  ) END
$$;
REVOKE ALL ON FUNCTION public.elcoders_can_access(uuid,text,uuid) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.elcoders_can_access(uuid,text,uuid) TO authenticated,service_role;

-- Replace the broad participant policies with active-arm and role-aware checks.
DROP POLICY IF EXISTS elcoders_projects_participant_read ON public.elcoders_projects;
CREATE POLICY elcoders_projects_read_authorized ON public.elcoders_projects FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'project.read',id)
);
DROP POLICY IF EXISTS elcoders_milestones_read ON public.elcoders_milestones;
DROP POLICY IF EXISTS elcoders_milestones_read_authorized ON public.elcoders_milestones;
CREATE POLICY elcoders_milestones_read_authorized ON public.elcoders_milestones FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'milestone.read',project_id)
);
DROP POLICY IF EXISTS elcoders_deliverables_read ON public.elcoders_deliverables;
DROP POLICY IF EXISTS elcoders_deliverables_read_authorized ON public.elcoders_deliverables;
CREATE POLICY elcoders_deliverables_read_authorized ON public.elcoders_deliverables FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'deliverable.read',project_id)
);
DROP POLICY IF EXISTS elcoders_invoices_read ON public.elcoders_invoices;
DROP POLICY IF EXISTS elcoders_invoices_read_authorized ON public.elcoders_invoices;
CREATE POLICY elcoders_invoices_read_authorized ON public.elcoders_invoices FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'invoice.read',project_id)
);
DROP POLICY IF EXISTS elcoders_time_entries_read ON public.elcoders_time_entries;
DROP POLICY IF EXISTS elcoders_time_entries_read_authorized ON public.elcoders_time_entries;
CREATE POLICY elcoders_time_entries_read_authorized ON public.elcoders_time_entries FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'time.read',project_id)
);
DROP POLICY IF EXISTS elcoders_payouts_read ON public.elcoders_payouts;
DROP POLICY IF EXISTS elcoders_payouts_read_authorized ON public.elcoders_payouts;
CREATE POLICY elcoders_payouts_read_authorized ON public.elcoders_payouts FOR SELECT TO authenticated USING (
  (developer_id=(SELECT auth.uid()) AND EXISTS (
    SELECT 1 FROM public.user_roles r JOIN public.elcoders_role_permissions rp ON rp.role=r.role
    WHERE r.user_id=(SELECT auth.uid()) AND r.arm='elcoders' AND r.status='active'
      AND r.role IN ('developer_senior','developer_junior') AND rp.permission='payout.read'
  )) OR public.elcoders_can_access((SELECT auth.uid()),'admin.payouts.read',NULL)
);
DROP POLICY IF EXISTS elcoders_wallets_owner_read ON public.elcoders_wallets;
DROP POLICY IF EXISTS elcoders_wallets_owner_read_authorized ON public.elcoders_wallets;
CREATE POLICY elcoders_wallets_owner_read_authorized ON public.elcoders_wallets FOR SELECT TO authenticated USING (
  user_id=(SELECT auth.uid()) AND EXISTS (
    SELECT 1 FROM public.user_roles r JOIN public.elcoders_role_permissions rp ON rp.role=r.role
    WHERE r.user_id=(SELECT auth.uid()) AND r.arm='elcoders' AND r.status='active'
      AND r.role IN ('developer_senior','developer_junior') AND rp.permission='payout.read'
  )
);
DROP POLICY IF EXISTS elcoders_conversations_read ON public.elcoders_conversations;
DROP POLICY IF EXISTS elcoders_conversations_read_authorized ON public.elcoders_conversations;
CREATE POLICY elcoders_conversations_read_authorized ON public.elcoders_conversations FOR SELECT TO authenticated USING (
  public.elcoders_can_access((SELECT auth.uid()),'message.read',project_id)
);
DROP POLICY IF EXISTS elcoders_messages_read ON public.elcoders_messages;
DROP POLICY IF EXISTS elcoders_messages_read_authorized ON public.elcoders_messages;
CREATE POLICY elcoders_messages_read_authorized ON public.elcoders_messages FOR SELECT TO authenticated USING (
  EXISTS (SELECT 1 FROM public.elcoders_conversations c WHERE c.id=elcoders_messages.channel_id
    AND public.elcoders_can_access((SELECT auth.uid()),'message.read',c.project_id))
);
DROP POLICY IF EXISTS elcoders_messages_insert ON public.elcoders_messages;
DROP POLICY IF EXISTS elcoders_messages_insert_authorized ON public.elcoders_messages;
CREATE POLICY elcoders_messages_insert_authorized ON public.elcoders_messages FOR INSERT TO authenticated WITH CHECK (
  sender_id=(SELECT auth.uid()) AND EXISTS (SELECT 1 FROM public.elcoders_conversations c
    WHERE c.id=elcoders_messages.channel_id
      AND public.elcoders_can_access((SELECT auth.uid()),'message.send',c.project_id))
);

CREATE OR REPLACE FUNCTION public.submit_elcoders_deliverable(
  p_user uuid,p_project uuid,p_title text,p_description text,p_files jsonb,p_git_commit text
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_id uuid;
BEGIN
  IF NOT public.elcoders_can_access(p_user,'deliverable.submit',p_project) THEN
    RAISE EXCEPTION 'assigned active ELCODERS developer required';
  END IF;
  IF p_title IS NULL OR length(btrim(p_title)) NOT BETWEEN 1 AND 180 OR
     p_files IS NULL OR jsonb_typeof(p_files)<>'array' THEN
    RAISE EXCEPTION 'valid deliverable title and files are required';
  END IF;
  INSERT INTO public.elcoders_deliverables(project_id,developer_id,title,description,files,git_commit,status)
  VALUES(p_project,p_user,btrim(p_title),NULLIF(btrim(COALESCE(p_description,'')),''),p_files,NULLIF(btrim(COALESCE(p_git_commit,'')),''),'pending_review')
  RETURNING id INTO v_id;
  RETURN v_id;
END $$;
REVOKE ALL ON FUNCTION public.submit_elcoders_deliverable(uuid,uuid,text,text,jsonb,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.submit_elcoders_deliverable(uuid,uuid,text,text,jsonb,text) TO service_role;

-- Account disabling and arm mismatch must terminate existing sessions' data access.
CREATE INDEX IF NOT EXISTS idx_elcoders_projects_assignment ON public.elcoders_projects(developer_id,senior_dev_id,status);
CREATE INDEX IF NOT EXISTS idx_elcoders_role_permissions_permission ON public.elcoders_role_permissions(permission,role);

CREATE TABLE IF NOT EXISTS public.elcoders_leads (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  source text NOT NULL CHECK (source IN ('consultation','careers','contact')),
  full_name text NOT NULL CHECK (char_length(full_name) BETWEEN 1 AND 160),
  email text NOT NULL CHECK (char_length(email) <= 320),
  company text,
  phone text,
  description text NOT NULL CHECK (char_length(description) BETWEEN 10 AND 10000),
  budget_range text,
  status text NOT NULL DEFAULT 'new' CHECK (status IN ('new','qualified','proposal','won','lost')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- This migration can be applied independently of the President foundation
-- migration. Ensure its metadata-only event sink and trigger function exist
-- before attaching ELCODERS triggers below.
CREATE TABLE IF NOT EXISTS public.president_event_stream (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  arm text NOT NULL,
  table_name text NOT NULL,
  action text NOT NULL CHECK(action IN ('insert','update','delete')),
  entity_id uuid,
  actor_id uuid,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_president_events_created ON public.president_event_stream(created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS idx_president_events_arm_created ON public.president_event_stream(arm,created_at DESC,id DESC);
ALTER TABLE public.president_event_stream ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.president_event_stream FROM anon,authenticated;
GRANT SELECT,INSERT ON public.president_event_stream TO service_role;
GRANT USAGE,SELECT ON SEQUENCE public.president_event_stream_id_seq TO service_role;

CREATE OR REPLACE FUNCTION public.broadcast_to_president()
RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE
  v_row jsonb;
  v_entity_id uuid;
  v_arm text;
  v_action text := lower(TG_OP);
  v_payload jsonb;
BEGIN
  v_row := CASE WHEN TG_OP='DELETE' THEN to_jsonb(OLD) ELSE to_jsonb(NEW) END;
  BEGIN v_entity_id := NULLIF(v_row->>'id','')::uuid; EXCEPTION WHEN OTHERS THEN v_entity_id := NULL; END;
  v_arm := CASE
    WHEN left(TG_TABLE_NAME,7)='elites_' THEN 'elites'
    WHEN left(TG_TABLE_NAME,9)='elcoders_' THEN 'elcoders'
    WHEN left(TG_TABLE_NAME,8)='elspace_' THEN 'elspace'
    WHEN left(TG_TABLE_NAME,9)='elaccess_' THEN 'elaccess'
    WHEN left(TG_TABLE_NAME,6)='nexel_' THEN 'nexel'
    ELSE COALESCE(NULLIF(v_row->>'arm',''),'global')
  END;
  v_payload := jsonb_build_object('redacted',true,'table',TG_TABLE_NAME);
  INSERT INTO public.president_event_stream(arm,table_name,action,entity_id,actor_id,payload)
  VALUES(v_arm,TG_TABLE_NAME,v_action,v_entity_id,auth.uid(),v_payload);
  PERFORM realtime.send(
    jsonb_build_object('arm',v_arm,'table',TG_TABLE_NAME,'action',v_action,'entity_id',v_entity_id,'payload',v_payload),
    'mutation','president:events',true
  );
  IF TG_OP='DELETE' THEN RETURN OLD; END IF;
  RETURN NEW;
END;
$$;
REVOKE ALL ON FUNCTION public.broadcast_to_president() FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.broadcast_to_president() TO service_role;

CREATE INDEX IF NOT EXISTS idx_elcoders_leads_pipeline ON public.elcoders_leads(status,created_at DESC);
ALTER TABLE public.elcoders_leads ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.elcoders_leads FROM anon,authenticated;
GRANT SELECT,INSERT,UPDATE ON public.elcoders_leads TO service_role;
DROP TRIGGER IF EXISTS trg_president_elcoders_leads ON public.elcoders_leads;
CREATE TRIGGER trg_president_elcoders_leads AFTER INSERT OR UPDATE OR DELETE ON public.elcoders_leads
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();
CREATE TABLE IF NOT EXISTS public.president_action_requests (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  arm text NOT NULL CHECK (arm IN ('elcoders')),
  requested_by uuid NOT NULL REFERENCES auth.users(id),
  action text NOT NULL,
  entity_type text NOT NULL,
  entity_id uuid NOT NULL,
  payload jsonb NOT NULL DEFAULT '{}'::jsonb,
  reason text NOT NULL CHECK (char_length(reason) BETWEEN 5 AND 1000),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected')),
  requested_at timestamptz NOT NULL DEFAULT now(),
  reviewed_by uuid REFERENCES auth.users(id),
  reviewed_at timestamptz,
  review_reason text
);
CREATE INDEX IF NOT EXISTS idx_president_action_requests_pending ON public.president_action_requests(arm,requested_at)
  WHERE status='pending';
ALTER TABLE public.president_action_requests ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.president_action_requests FROM anon,authenticated;
GRANT SELECT,INSERT,UPDATE ON public.president_action_requests TO service_role;
DROP TRIGGER IF EXISTS trg_president_elcoders_action_requests ON public.president_action_requests;
CREATE TRIGGER trg_president_elcoders_action_requests AFTER INSERT OR UPDATE OR DELETE ON public.president_action_requests
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();

CREATE OR REPLACE FUNCTION public.request_elcoders_lead_status(
  p_actor uuid,p_lead uuid,p_status text,p_reason text
) RETURNS uuid LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_id uuid;
BEGIN
  IF p_status NOT IN ('new','qualified','proposal','won','lost') OR char_length(btrim(COALESCE(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN
    RAISE EXCEPTION 'valid lead status and reason required';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.user_roles r JOIN public.admin_profiles a ON a.user_id=r.user_id
    WHERE r.user_id=p_actor AND r.arm='elcoders' AND r.role='md_elcoders' AND r.status='active' AND a.mfa_verified=true) THEN
    RAISE EXCEPTION 'MFA verified ELCODERS MD required';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.elcoders_leads WHERE id=p_lead) THEN RAISE EXCEPTION 'lead not found'; END IF;
  INSERT INTO public.president_action_requests(arm,requested_by,action,entity_type,entity_id,payload,reason)
  VALUES('elcoders',p_actor,'lead.status.update','elcoders_lead',p_lead,jsonb_build_object('status',p_status),btrim(p_reason))
  RETURNING id INTO v_id;
  RETURN v_id;
END $$;
REVOKE ALL ON FUNCTION public.request_elcoders_lead_status(uuid,uuid,text,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.request_elcoders_lead_status(uuid,uuid,text,text) TO service_role;

CREATE OR REPLACE FUNCTION public.president_review_action_request(
  p_actor uuid,p_request uuid,p_decision text,p_reason text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_req public.president_action_requests%ROWTYPE; v_status text;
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
    ELSE
      RAISE EXCEPTION 'unsupported President action';
    END IF;
  END IF;
  UPDATE public.president_action_requests SET status=CASE WHEN p_decision='approve' THEN 'approved' ELSE 'rejected' END,
    reviewed_by=p_actor,reviewed_at=now(),review_reason=btrim(p_reason) WHERE id=p_request;
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
    VALUES(p_actor,'president','president','action_request.'||p_decision,v_req.entity_type,v_req.entity_id,v_req.arm,
      jsonb_build_object('request_id',p_request,'action',v_req.action,'request_reason',v_req.reason,'review_reason',btrim(p_reason)),'success');
END $$;
REVOKE ALL ON FUNCTION public.president_review_action_request(uuid,uuid,text,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.president_review_action_request(uuid,uuid,text,text) TO service_role;

-- Developer accounts remain pending until the President performs a fresh
-- password + TOTP check through the President service.
CREATE OR REPLACE FUNCTION public.president_review_elcoders_application(
  p_actor uuid,p_user uuid,p_decision text,p_reason text
) RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_role text;
BEGIN
  IF p_decision NOT IN ('approve','reject') OR char_length(btrim(COALESCE(p_reason,''))) NOT BETWEEN 5 AND 1000 THEN
    RAISE EXCEPTION 'valid decision and review reason required';
  END IF;
  IF NOT EXISTS (SELECT 1 FROM public.president_accounts WHERE user_id=p_actor AND role='president' AND totp_verified=true) THEN
    RAISE EXCEPTION 'verified President required';
  END IF;
  SELECT role INTO v_role FROM public.user_roles
    WHERE user_id=p_user AND arm='elcoders' AND status='pending'
      AND role IN ('developer_senior','developer_junior') FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'pending ELCODERS developer application not found'; END IF;
  UPDATE public.user_roles SET status=CASE WHEN p_decision='approve' THEN 'active' ELSE 'revoked' END,
    granted_by=p_actor,granted_at=now()
    WHERE user_id=p_user AND arm='elcoders' AND role=v_role AND status='pending';
  INSERT INTO public.global_audit_log(actor_id,actor_role,actor_arm,action,entity_type,entity_id,arm,payload,status)
    VALUES(p_actor,'president','president','elcoders.application.'||p_decision,'user_role',p_user,'elcoders',
      jsonb_build_object('role',v_role,'reason',btrim(p_reason)),'success');
END $$;
REVOKE ALL ON FUNCTION public.president_review_elcoders_application(uuid,uuid,text,text) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.president_review_elcoders_application(uuid,uuid,text,text) TO service_role;

-- Include arm role state changes in the President's redacted event stream.
DROP TRIGGER IF EXISTS trg_president_user_role_events ON public.user_roles;
CREATE TRIGGER trg_president_user_role_events
AFTER INSERT OR UPDATE OR DELETE ON public.user_roles
FOR EACH ROW EXECUTE FUNCTION public.broadcast_to_president();
