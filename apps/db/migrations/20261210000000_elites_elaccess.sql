-- ELITES + EL ACCESS data foundation. Registration remains arm-scoped while
-- auth.users and the payment ledger are shared across the platform.
ALTER TABLE public.arm_profiles DROP CONSTRAINT IF EXISTS arm_profiles_arm_check;
ALTER TABLE public.arm_profiles ADD CONSTRAINT arm_profiles_arm_check
  CHECK (arm IN ('elites','elcoders','elspace','elaccess','nexel'));
ALTER TABLE public.payments DROP CONSTRAINT IF EXISTS payments_arm_check;
ALTER TABLE public.payments ADD CONSTRAINT payments_arm_check
  CHECK (arm IN ('elites','elcoders','elspace','elaccess','nexel'));
ALTER TABLE public.payments DROP CONSTRAINT IF EXISTS payments_purpose_check;
ALTER TABLE public.payments ADD CONSTRAINT payments_purpose_check
  CHECK (purpose IN ('invoice','deposit','milestone','escrow','subscription','course','mentorship_session','premium_verification','stipend_escrow'));
ALTER TABLE public.profiles ADD COLUMN IF NOT EXISTS ranks jsonb NOT NULL DEFAULT '{}'::jsonb;
ALTER TABLE public.crm_leads ADD COLUMN IF NOT EXISTS arm text;
ALTER TABLE public.crm_leads ADD COLUMN IF NOT EXISTS metadata jsonb NOT NULL DEFAULT '{}'::jsonb;

-- Verification documents are stored in a private bucket. The auth service
-- uploads them with service-role credentials; never expose object URLs publicly.
INSERT INTO storage.buckets(id,name,public)
VALUES('elaccess-documents','elaccess-documents',false)
ON CONFLICT(id) DO UPDATE SET public=false;

CREATE TABLE IF NOT EXISTS public.elites_courses (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), tutor_id uuid REFERENCES auth.users(id),
  title text NOT NULL, slug text NOT NULL UNIQUE, description text NOT NULL DEFAULT '',
  stack text NOT NULL, rank_required text NOT NULL CHECK (rank_required IN ('E','D','C','B','A','S')),
  cover_url text, price numeric(10,2) NOT NULL DEFAULT 0 CHECK (price>=0), currency text NOT NULL DEFAULT 'NGN',
  is_subscription boolean NOT NULL DEFAULT false, duration_mins integer CHECK (duration_mins IS NULL OR duration_mins>=0),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','pending_approval','published','unpublished','archived')),
  published_at timestamptz, approved_by uuid REFERENCES auth.users(id), rating_avg numeric(3,2) NOT NULL DEFAULT 0,
  rating_count integer NOT NULL DEFAULT 0, enrolled_count integer NOT NULL DEFAULT 0,
  source_url text, source_repo text, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_elites_courses_catalog ON public.elites_courses(status,stack,rank_required);
CREATE TABLE IF NOT EXISTS public.elites_coupons (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), email text NOT NULL, code text NOT NULL UNIQUE,
  percent_off integer NOT NULL DEFAULT 50 CHECK(percent_off BETWEEN 1 AND 100),
  applies_to text NOT NULL DEFAULT 'first_course' CHECK(applies_to='first_course'),
  expires_at timestamptz NOT NULL, redeemed_by uuid REFERENCES auth.users(id),
  payment_id uuid REFERENCES public.payments(id), redeemed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE public.elites_coupons ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON public.elites_coupons FROM PUBLIC,anon,authenticated;
GRANT ALL ON public.elites_coupons TO service_role;
CREATE TABLE IF NOT EXISTS public.elites_modules (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), course_id uuid NOT NULL REFERENCES public.elites_courses(id) ON DELETE CASCADE,
  title text NOT NULL, description text, sort_order integer NOT NULL, UNIQUE(course_id,sort_order)
);
CREATE TABLE IF NOT EXISTS public.elites_lessons (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), module_id uuid NOT NULL REFERENCES public.elites_modules(id) ON DELETE CASCADE,
  title text NOT NULL, description text, video_url text, transcript text, duration_mins integer,
  sort_order integer NOT NULL, is_free boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now(), UNIQUE(module_id,sort_order)
);
CREATE TABLE IF NOT EXISTS public.elites_quizzes (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), module_id uuid NOT NULL REFERENCES public.elites_modules(id) ON DELETE CASCADE,
  title text NOT NULL, pass_score integer NOT NULL DEFAULT 80 CHECK (pass_score BETWEEN 1 AND 100), questions jsonb NOT NULL DEFAULT '[]'
);
CREATE TABLE IF NOT EXISTS public.elites_enrollments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES public.elites_courses(id) ON DELETE CASCADE, payment_id uuid REFERENCES public.payments(id),
  progress_pct integer NOT NULL DEFAULT 0 CHECK(progress_pct BETWEEN 0 AND 100), enrolled_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz, UNIQUE(user_id,course_id)
);
CREATE TABLE IF NOT EXISTS public.elites_lesson_progress (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  lesson_id uuid NOT NULL REFERENCES public.elites_lessons(id) ON DELETE CASCADE, completed boolean NOT NULL DEFAULT false,
  last_position_secs integer NOT NULL DEFAULT 0 CHECK(last_position_secs>=0), completed_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(), UNIQUE(user_id,lesson_id)
);
CREATE TABLE IF NOT EXISTS public.elites_assignments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), module_id uuid NOT NULL REFERENCES public.elites_modules(id) ON DELETE CASCADE,
  title text NOT NULL, description text, due_days integer, is_auto_graded boolean NOT NULL DEFAULT false, test_cases jsonb NOT NULL DEFAULT '[]'
);
CREATE TABLE IF NOT EXISTS public.elites_submissions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), assignment_id uuid NOT NULL REFERENCES public.elites_assignments(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE, files jsonb NOT NULL DEFAULT '[]', content text,
  score integer, feedback text, status text NOT NULL DEFAULT 'submitted' CHECK(status IN ('submitted','graded','returned')),
  submitted_at timestamptz NOT NULL DEFAULT now(), graded_at timestamptz, graded_by uuid REFERENCES auth.users(id)
);
CREATE TABLE IF NOT EXISTS public.elites_certificates (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  course_id uuid REFERENCES public.elites_courses(id), type text NOT NULL CHECK(type IN ('course','capstone','rank')),
  pdf_url text, verify_code text NOT NULL UNIQUE, issued_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elites_rank_history (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  stack text NOT NULL, from_rank text CHECK(from_rank IS NULL OR from_rank IN ('E','D','C','B','A','S')),
  to_rank text NOT NULL CHECK(to_rank IN ('E','D','C','B','A','S')), reason text,
  actor_id uuid REFERENCES auth.users(id), auto boolean NOT NULL DEFAULT false, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elites_mentor_applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  stack text NOT NULL, pitch text NOT NULL CHECK(length(pitch)>=300), teaching_sample_url text,
  status text NOT NULL DEFAULT 'submitted' CHECK(status IN ('submitted','in_review','approved','rejected','more_info')),
  reviewer_id uuid REFERENCES auth.users(id), review_notes text, created_at timestamptz NOT NULL DEFAULT now(), reviewed_at timestamptz
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_elites_one_open_mentor_application ON public.elites_mentor_applications(user_id,stack) WHERE status IN ('submitted','in_review','more_info');
CREATE TABLE IF NOT EXISTS public.elites_mentor_profiles (
  user_id uuid PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE, headline text, bio text,
  hourly_rate numeric(10,2) NOT NULL DEFAULT 0, currency text NOT NULL DEFAULT 'NGN', languages text[] NOT NULL DEFAULT '{English}',
  timezone text NOT NULL DEFAULT 'Africa/Lagos', session_30_price numeric(10,2), session_60_price numeric(10,2),
  status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','suspended','revoked')),
  rating_avg numeric(3,2) NOT NULL DEFAULT 0, rating_count integer NOT NULL DEFAULT 0, sessions_done integer NOT NULL DEFAULT 0,
  approved_by uuid REFERENCES auth.users(id), approved_at timestamptz, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elites_mentor_stacks (
  mentor_id uuid NOT NULL REFERENCES public.elites_mentor_profiles(user_id) ON DELETE CASCADE,
  stack text NOT NULL, verified boolean NOT NULL DEFAULT false, PRIMARY KEY(mentor_id,stack)
);
CREATE TABLE IF NOT EXISTS public.elites_mentor_availability (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), mentor_id uuid NOT NULL REFERENCES public.elites_mentor_profiles(user_id) ON DELETE CASCADE,
  day_of_week integer NOT NULL CHECK(day_of_week BETWEEN 0 AND 6), start_time time NOT NULL, end_time time NOT NULL,
  active boolean NOT NULL DEFAULT true, CHECK(end_time>start_time)
);
CREATE TABLE IF NOT EXISTS public.elites_mentorship_sessions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), learner_id uuid NOT NULL REFERENCES auth.users(id),
  mentor_id uuid NOT NULL REFERENCES public.elites_mentor_profiles(user_id), stack text NOT NULL, topic text NOT NULL,
  notes text, scheduled_at timestamptz NOT NULL, duration_min integer NOT NULL DEFAULT 30 CHECK(duration_min IN (30,60)),
  status text NOT NULL DEFAULT 'pending_payment' CHECK(status IN ('pending_payment','confirmed','in_progress','completed','cancelled','no_show')),
  meeting_url text, amount numeric(10,2) CHECK(amount IS NULL OR amount>=0), currency text NOT NULL DEFAULT 'NGN',
  payment_id uuid REFERENCES public.payments(id), cancelled_by uuid REFERENCES auth.users(id), cancel_reason text,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elites_session_feedback (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), session_id uuid NOT NULL UNIQUE REFERENCES public.elites_mentorship_sessions(id) ON DELETE CASCADE,
  author_id uuid NOT NULL REFERENCES auth.users(id), rating integer NOT NULL CHECK(rating BETWEEN 1 AND 5), comment text,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elites_payouts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), tutor_id uuid NOT NULL REFERENCES auth.users(id), amount numeric(10,2) NOT NULL CHECK(amount>0),
  currency text NOT NULL DEFAULT 'NGN', status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','approved','processing','paid','rejected')),
  requested_at timestamptz NOT NULL DEFAULT now(), approved_by uuid REFERENCES auth.users(id), paid_at timestamptz,
  paystack_transfer_code text, paystack_recipient_code text
);

CREATE TABLE IF NOT EXISTS public.elaccess_documents (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
  document_type text NOT NULL CHECK(document_type IN ('ssce','degree_enrollment','degree_certificate','skill_portfolio','skill_certificate','skill_github','business_registration','cv','application_letter')),
  file_url text NOT NULL, file_name text NOT NULL, verified boolean NOT NULL DEFAULT false, verified_by uuid REFERENCES auth.users(id),
  verified_at timestamptz, rejection_reason text, uploaded_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_elaccess_documents_user ON public.elaccess_documents(user_id,document_type);
CREATE TABLE IF NOT EXISTS public.elaccess_company_profiles (
  user_id uuid PRIMARY KEY REFERENCES auth.users(id) ON DELETE CASCADE, company_name text NOT NULL,
  slug text NOT NULL UNIQUE, industry text NOT NULL, company_size text, website text, country text,
  about text, logo_url text, verified boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_internships (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), company_id uuid NOT NULL REFERENCES auth.users(id), title text NOT NULL,
  slug text NOT NULL UNIQUE, description text NOT NULL, responsibilities jsonb NOT NULL DEFAULT '[]',
  requirements_must jsonb NOT NULL DEFAULT '[]', requirements_nice jsonb NOT NULL DEFAULT '[]', stack text NOT NULL,
  duration_months integer, start_date date, stipend numeric(10,2) NOT NULL DEFAULT 0 CHECK(stipend>=0),
  currency text NOT NULL DEFAULT 'NGN', location_type text CHECK(location_type IN ('remote','onsite','hybrid')), location_city text,
  openings integer NOT NULL DEFAULT 1 CHECK(openings>0), deadline date,
  status text NOT NULL DEFAULT 'draft' CHECK(status IN ('draft','open','paused','closed')),
  created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_elaccess_internships_public ON public.elaccess_internships(status,stack,deadline);
CREATE TABLE IF NOT EXISTS public.elaccess_applications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), internship_id uuid NOT NULL REFERENCES public.elaccess_internships(id) ON DELETE CASCADE,
  intern_id uuid NOT NULL REFERENCES auth.users(id), why text NOT NULL CHECK(length(why)>=200), projects jsonb NOT NULL DEFAULT '[]',
  start_date date, status text NOT NULL DEFAULT 'submitted' CHECK(status IN ('submitted','screening','shortlisted','interview_scheduled','interviewed','offer_received','accepted','placed','rejected','withdrawn')),
  applied_at timestamptz NOT NULL DEFAULT now(), status_changed_at timestamptz NOT NULL DEFAULT now(), UNIQUE(internship_id,intern_id)
);
CREATE TABLE IF NOT EXISTS public.elaccess_interviews (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.elaccess_applications(id) ON DELETE CASCADE,
  scheduled_at timestamptz NOT NULL, duration_min integer NOT NULL DEFAULT 30 CHECK(duration_min>0), meeting_url text, interviewer text,
  status text NOT NULL DEFAULT 'scheduled' CHECK(status IN ('scheduled','completed','cancelled','no_show')), notes text
);
CREATE TABLE IF NOT EXISTS public.elaccess_offers (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL REFERENCES public.elaccess_applications(id) ON DELETE CASCADE,
  role text NOT NULL, start_date date NOT NULL, end_date date NOT NULL, stipend numeric(10,2), currency text NOT NULL DEFAULT 'NGN',
  mentor_id uuid REFERENCES auth.users(id), offer_pdf_url text,
  status text NOT NULL DEFAULT 'sent' CHECK(status IN ('sent','accepted','declined','expired')),
  sent_at timestamptz NOT NULL DEFAULT now(), responded_at timestamptz, CHECK(end_date>=start_date)
);
CREATE TABLE IF NOT EXISTS public.elaccess_placements (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), application_id uuid NOT NULL UNIQUE REFERENCES public.elaccess_applications(id),
  intern_id uuid NOT NULL REFERENCES auth.users(id), company_id uuid NOT NULL REFERENCES auth.users(id),
  internship_id uuid NOT NULL REFERENCES public.elaccess_internships(id), mentor_id uuid REFERENCES auth.users(id),
  start_date date NOT NULL, expected_end date NOT NULL, actual_end date,
  status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','completed','terminated')), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_tasks (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), placement_id uuid NOT NULL REFERENCES public.elaccess_placements(id) ON DELETE CASCADE,
  assigned_by uuid NOT NULL REFERENCES auth.users(id), title text NOT NULL, description text, due_date date,
  status text NOT NULL DEFAULT 'assigned' CHECK(status IN ('assigned','in_progress','submitted','approved','revision_requested')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_task_submissions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), task_id uuid NOT NULL REFERENCES public.elaccess_tasks(id) ON DELETE CASCADE,
  intern_id uuid NOT NULL REFERENCES auth.users(id), description text, files jsonb NOT NULL DEFAULT '[]',
  status text NOT NULL DEFAULT 'pending_review' CHECK(status IN ('pending_review','approved','revision_requested')),
  feedback text, submitted_at timestamptz NOT NULL DEFAULT now(), reviewed_at timestamptz
);
CREATE TABLE IF NOT EXISTS public.elaccess_hours (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), placement_id uuid NOT NULL REFERENCES public.elaccess_placements(id) ON DELETE CASCADE,
  intern_id uuid NOT NULL REFERENCES auth.users(id), date date NOT NULL, hours numeric(4,2) NOT NULL CHECK(hours>0 AND hours<=24),
  description text, approved boolean NOT NULL DEFAULT false, approved_by uuid REFERENCES auth.users(id), approved_at timestamptz,
  UNIQUE(placement_id,date)
);
CREATE TABLE IF NOT EXISTS public.elaccess_feedback (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), placement_id uuid NOT NULL REFERENCES public.elaccess_placements(id) ON DELETE CASCADE,
  author_id uuid NOT NULL REFERENCES auth.users(id), feedback_type text NOT NULL CHECK(feedback_type IN ('mid_term','final','mentor')),
  rating integer CHECK(rating BETWEEN 1 AND 5), strengths text, improvements text, overall text, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_certificates (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), placement_id uuid NOT NULL REFERENCES public.elaccess_placements(id),
  intern_id uuid NOT NULL REFERENCES auth.users(id), company_id uuid NOT NULL REFERENCES auth.users(id),
  pdf_url text, verify_code text NOT NULL UNIQUE, issued_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_subscriptions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), company_id uuid NOT NULL REFERENCES auth.users(id), plan_code text NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','past_due','cancelled')),
  current_period_start timestamptz, current_period_end timestamptz,
  paystack_subscription_code text, paystack_email_token text, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE IF NOT EXISTS public.elaccess_premium_verifications (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(), intern_id uuid NOT NULL REFERENCES auth.users(id),
  amount numeric(10,2) NOT NULL DEFAULT 5000 CHECK(amount>0), currency text NOT NULL DEFAULT 'NGN',
  payment_id uuid REFERENCES public.payments(id), status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','paid','failed','refunded')),
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_pending_elites_course_payment ON public.payments(user_id,related_id)
  WHERE arm='elites' AND purpose='course' AND status='pending';
CREATE UNIQUE INDEX IF NOT EXISTS idx_pending_elites_session_payment ON public.payments(user_id,related_id)
  WHERE arm='elites' AND purpose='mentorship_session' AND status='pending';
CREATE UNIQUE INDEX IF NOT EXISTS idx_pending_elaccess_premium_payment ON public.payments(user_id,related_id)
  WHERE arm='elaccess' AND purpose='premium_verification' AND status='pending';
CREATE UNIQUE INDEX IF NOT EXISTS idx_one_pending_course_coupon_payment ON public.payments((metadata->>'coupon_code'))
  WHERE arm='elites' AND purpose='course' AND status='pending' AND metadata ? 'coupon_code';

-- Restrict direct writes; trusted Go handlers perform verification, ranking,
-- payment fulfillment and lifecycle transitions. These SELECT policies expose
-- only the owning learner/tutor/company and the matching arm's administrators.
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['elites_courses','elites_modules','elites_lessons','elites_quizzes','elites_enrollments','elites_lesson_progress','elites_assignments','elites_submissions','elites_certificates','elites_rank_history','elites_mentor_applications','elites_mentor_profiles','elites_mentor_stacks','elites_mentor_availability','elites_mentorship_sessions','elites_session_feedback','elites_payouts','elaccess_documents','elaccess_company_profiles','elaccess_internships','elaccess_applications','elaccess_interviews','elaccess_offers','elaccess_placements','elaccess_tasks','elaccess_task_submissions','elaccess_hours','elaccess_feedback','elaccess_certificates','elaccess_subscriptions','elaccess_premium_verifications'] LOOP
    EXECUTE format('ALTER TABLE public.%I ENABLE ROW LEVEL SECURITY',t);
    EXECUTE format('REVOKE ALL ON public.%I FROM anon,authenticated',t);
    EXECUTE format('GRANT SELECT ON public.%I TO authenticated',t);
    EXECUTE format('GRANT ALL ON public.%I TO service_role',t);
  END LOOP;
END $$;

DROP POLICY IF EXISTS elites_courses_public_read ON public.elites_courses;
CREATE POLICY elites_courses_public_read ON public.elites_courses FOR SELECT TO anon,authenticated USING(status='published' AND (tutor_id IS NULL OR EXISTS(
  SELECT 1 FROM public.user_roles r WHERE r.user_id=tutor_id AND r.arm='elites' AND r.role='tutor' AND r.status='active')));
DROP POLICY IF EXISTS elites_courses_arm_read ON public.elites_courses;
CREATE POLICY elites_courses_arm_read ON public.elites_courses FOR SELECT TO authenticated USING(
  tutor_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_modules_catalog_read ON public.elites_modules;
CREATE POLICY elites_modules_catalog_read ON public.elites_modules FOR SELECT TO anon,authenticated USING(EXISTS(
  SELECT 1 FROM public.elites_courses c WHERE c.id=course_id AND (c.status='published' OR c.tutor_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'))));
DROP POLICY IF EXISTS elites_lessons_catalog_read ON public.elites_lessons;
CREATE POLICY elites_lessons_catalog_read ON public.elites_lessons FOR SELECT TO anon,authenticated USING(is_free AND EXISTS(
  SELECT 1 FROM public.elites_modules m JOIN public.elites_courses c ON c.id=m.course_id
  WHERE m.id=module_id AND (c.status='published' OR c.tutor_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'))));
DROP POLICY IF EXISTS elites_enrollments_owner_read ON public.elites_enrollments;
CREATE POLICY elites_enrollments_owner_read ON public.elites_enrollments FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_lesson_progress_owner_read ON public.elites_lesson_progress;
CREATE POLICY elites_lesson_progress_owner_read ON public.elites_lesson_progress FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_submissions_owner_read ON public.elites_submissions;
CREATE POLICY elites_submissions_owner_read ON public.elites_submissions FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites') OR EXISTS(SELECT 1 FROM public.elites_courses c JOIN public.elites_modules m ON m.course_id=c.id WHERE m.id=(SELECT module_id FROM public.elites_assignments WHERE id=assignment_id) AND c.tutor_id=(SELECT auth.uid())));
DROP POLICY IF EXISTS elites_certificates_owner_read ON public.elites_certificates;
CREATE POLICY elites_certificates_owner_read ON public.elites_certificates FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_rank_history_owner_read ON public.elites_rank_history;
CREATE POLICY elites_rank_history_owner_read ON public.elites_rank_history FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_applications_owner_read ON public.elites_mentor_applications;
CREATE POLICY elites_applications_owner_read ON public.elites_mentor_applications FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_mentor_public_read ON public.elites_mentor_profiles;
CREATE POLICY elites_mentor_public_read ON public.elites_mentor_profiles FOR SELECT TO anon,authenticated USING(status='active');
DROP POLICY IF EXISTS elites_mentor_stacks_public_read ON public.elites_mentor_stacks;
CREATE POLICY elites_mentor_stacks_public_read ON public.elites_mentor_stacks FOR SELECT TO anon,authenticated USING(verified AND EXISTS(
  SELECT 1 FROM public.elites_mentor_profiles m WHERE m.user_id=mentor_id AND m.status='active'));
DROP POLICY IF EXISTS elites_mentor_availability_public_read ON public.elites_mentor_availability;
CREATE POLICY elites_mentor_availability_public_read ON public.elites_mentor_availability FOR SELECT TO anon,authenticated USING(active AND EXISTS(SELECT 1 FROM public.elites_mentor_profiles m WHERE m.user_id=mentor_id AND m.status='active'));
DROP POLICY IF EXISTS elites_sessions_participant_read ON public.elites_mentorship_sessions;
CREATE POLICY elites_sessions_participant_read ON public.elites_mentorship_sessions FOR SELECT TO authenticated USING(learner_id=(SELECT auth.uid()) OR mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));
DROP POLICY IF EXISTS elites_payout_owner_read ON public.elites_payouts;
CREATE POLICY elites_payout_owner_read ON public.elites_payouts FOR SELECT TO authenticated USING(tutor_id=(SELECT auth.uid()) OR public.is_arm_admin('elites'));

DROP POLICY IF EXISTS elaccess_internships_public_read ON public.elaccess_internships;
CREATE POLICY elaccess_internships_public_read ON public.elaccess_internships FOR SELECT TO anon,authenticated USING(status='open' AND EXISTS(
  SELECT 1 FROM public.user_roles r WHERE r.user_id=company_id AND r.arm='elaccess' AND r.role='company' AND r.status='active'));
DROP POLICY IF EXISTS elaccess_internships_company_read ON public.elaccess_internships;
CREATE POLICY elaccess_internships_company_read ON public.elaccess_internships FOR SELECT TO authenticated USING(company_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_documents_owner_read ON public.elaccess_documents;
CREATE POLICY elaccess_documents_owner_read ON public.elaccess_documents FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_company_profile_private_read ON public.elaccess_company_profiles;
CREATE POLICY elaccess_company_profile_private_read ON public.elaccess_company_profiles FOR SELECT TO authenticated USING(user_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_company_profile_public_read ON public.elaccess_company_profiles;
CREATE POLICY elaccess_company_profile_public_read ON public.elaccess_company_profiles FOR SELECT TO anon,authenticated USING(verified AND EXISTS(
  SELECT 1 FROM public.user_roles r WHERE r.user_id=user_id AND r.arm='elaccess' AND r.role='company' AND r.status='active'));
DROP POLICY IF EXISTS elaccess_applications_participant_read ON public.elaccess_applications;
CREATE POLICY elaccess_applications_participant_read ON public.elaccess_applications FOR SELECT TO authenticated USING(
  intern_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess') OR EXISTS(SELECT 1 FROM public.elaccess_internships i WHERE i.id=internship_id AND i.company_id=(SELECT auth.uid())));
DROP POLICY IF EXISTS elaccess_interviews_participant_read ON public.elaccess_interviews;
CREATE POLICY elaccess_interviews_participant_read ON public.elaccess_interviews FOR SELECT TO authenticated USING(EXISTS(
  SELECT 1 FROM public.elaccess_applications a JOIN public.elaccess_internships i ON i.id=a.internship_id
  WHERE a.id=application_id AND (a.intern_id=(SELECT auth.uid()) OR i.company_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_offers_participant_read ON public.elaccess_offers;
CREATE POLICY elaccess_offers_participant_read ON public.elaccess_offers FOR SELECT TO authenticated USING(EXISTS(
  SELECT 1 FROM public.elaccess_applications a JOIN public.elaccess_internships i ON i.id=a.internship_id
  WHERE a.id=application_id AND (a.intern_id=(SELECT auth.uid()) OR i.company_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_placements_participant_read ON public.elaccess_placements;
CREATE POLICY elaccess_placements_participant_read ON public.elaccess_placements FOR SELECT TO authenticated USING(intern_id=(SELECT auth.uid()) OR company_id=(SELECT auth.uid()) OR mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_tasks_participant_read ON public.elaccess_tasks;
CREATE POLICY elaccess_tasks_participant_read ON public.elaccess_tasks FOR SELECT TO authenticated USING(EXISTS(SELECT 1 FROM public.elaccess_placements p WHERE p.id=placement_id AND (p.intern_id=(SELECT auth.uid()) OR p.company_id=(SELECT auth.uid()) OR p.mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_submissions_participant_read ON public.elaccess_task_submissions;
CREATE POLICY elaccess_submissions_participant_read ON public.elaccess_task_submissions FOR SELECT TO authenticated USING(intern_id=(SELECT auth.uid()) OR EXISTS(SELECT 1 FROM public.elaccess_tasks t JOIN public.elaccess_placements p ON p.id=t.placement_id WHERE t.id=task_id AND (p.company_id=(SELECT auth.uid()) OR p.mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_hours_participant_read ON public.elaccess_hours;
CREATE POLICY elaccess_hours_participant_read ON public.elaccess_hours FOR SELECT TO authenticated USING(intern_id=(SELECT auth.uid()) OR EXISTS(SELECT 1 FROM public.elaccess_placements p WHERE p.id=placement_id AND (p.company_id=(SELECT auth.uid()) OR p.mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_feedback_participant_read ON public.elaccess_feedback;
CREATE POLICY elaccess_feedback_participant_read ON public.elaccess_feedback FOR SELECT TO authenticated USING(author_id=(SELECT auth.uid()) OR EXISTS(SELECT 1 FROM public.elaccess_placements p WHERE p.id=placement_id AND (p.intern_id=(SELECT auth.uid()) OR p.company_id=(SELECT auth.uid()) OR p.mentor_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'))));
DROP POLICY IF EXISTS elaccess_certificates_owner_read ON public.elaccess_certificates;
CREATE POLICY elaccess_certificates_owner_read ON public.elaccess_certificates FOR SELECT TO authenticated USING(intern_id=(SELECT auth.uid()) OR company_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_subscriptions_owner_read ON public.elaccess_subscriptions;
CREATE POLICY elaccess_subscriptions_owner_read ON public.elaccess_subscriptions FOR SELECT TO authenticated USING(company_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));
DROP POLICY IF EXISTS elaccess_premium_owner_read ON public.elaccess_premium_verifications;
CREATE POLICY elaccess_premium_owner_read ON public.elaccess_premium_verifications FOR SELECT TO authenticated USING(intern_id=(SELECT auth.uid()) OR public.is_arm_admin('elaccess'));

CREATE OR REPLACE FUNCTION public.elites_rank_history_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  UPDATE public.profiles SET ranks=coalesce(ranks,'{}'::jsonb)||jsonb_build_object(NEW.stack,NEW.to_rank),updated_at=now() WHERE user_id=NEW.user_id;
  PERFORM realtime.send(jsonb_build_object('stack',NEW.stack,'rank',NEW.to_rank,'from_rank',NEW.from_rank,'reason',NEW.reason),'rank_changed','user:'||NEW.user_id::text,true);
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elites_rank_history_broadcast ON public.elites_rank_history;
CREATE TRIGGER trg_elites_rank_history_broadcast AFTER INSERT ON public.elites_rank_history
FOR EACH ROW EXECUTE FUNCTION public.elites_rank_history_broadcast();

CREATE OR REPLACE FUNCTION public.elites_course_published_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  IF NEW.status='published' AND OLD.status IS DISTINCT FROM NEW.status THEN
    PERFORM realtime.send(jsonb_build_object('course_id',NEW.id,'slug',NEW.slug),'course_published','elites:review',true);
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elites_course_published_broadcast ON public.elites_courses;
CREATE TRIGGER trg_elites_course_published_broadcast AFTER UPDATE ON public.elites_courses
FOR EACH ROW EXECUTE FUNCTION public.elites_course_published_broadcast();

CREATE OR REPLACE FUNCTION public.elites_session_booked_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  IF NEW.status='confirmed' THEN
    PERFORM realtime.send(jsonb_build_object('session_id',NEW.id,'scheduled_at',NEW.scheduled_at),'session_booked','user:'||NEW.learner_id::text,true);
    PERFORM realtime.send(jsonb_build_object('session_id',NEW.id,'scheduled_at',NEW.scheduled_at),'session_booked','user:'||NEW.mentor_id::text,true);
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elites_session_booked_broadcast ON public.elites_mentorship_sessions;
CREATE TRIGGER trg_elites_session_booked_broadcast AFTER INSERT OR UPDATE OF status ON public.elites_mentorship_sessions
FOR EACH ROW EXECUTE FUNCTION public.elites_session_booked_broadcast();

CREATE OR REPLACE FUNCTION public.elites_enrollment_confirmed_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  UPDATE public.elites_courses SET enrolled_count=enrolled_count+1,updated_at=now() WHERE id=NEW.course_id;
  PERFORM realtime.send(jsonb_build_object('enrollment_id',NEW.id,'course_id',NEW.course_id),'enrollment_confirmed','user:'||NEW.user_id::text,true);
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elites_enrollment_confirmed_broadcast ON public.elites_enrollments;
CREATE TRIGGER trg_elites_enrollment_confirmed_broadcast AFTER INSERT ON public.elites_enrollments
FOR EACH ROW EXECUTE FUNCTION public.elites_enrollment_confirmed_broadcast();

CREATE OR REPLACE FUNCTION public.elaccess_application_status_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_company uuid;
BEGIN
  IF NEW.status IS DISTINCT FROM OLD.status THEN
    SELECT company_id INTO v_company FROM public.elaccess_internships WHERE id=NEW.internship_id;
    PERFORM realtime.send(jsonb_build_object('application_id',NEW.id,'status',NEW.status),'application_status_changed','user:'||NEW.intern_id::text,true);
    PERFORM realtime.send(jsonb_build_object('application_id',NEW.id,'status',NEW.status),'application_status_changed','user:'||v_company::text,true);
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elaccess_application_status_broadcast ON public.elaccess_applications;
CREATE TRIGGER trg_elaccess_application_status_broadcast AFTER UPDATE OF status ON public.elaccess_applications
FOR EACH ROW EXECUTE FUNCTION public.elaccess_application_status_broadcast();

CREATE OR REPLACE FUNCTION public.elaccess_application_submitted_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_company uuid;
BEGIN
  SELECT company_id INTO v_company FROM public.elaccess_internships WHERE id=NEW.internship_id;
  PERFORM realtime.send(jsonb_build_object('application_id',NEW.id,'internship_id',NEW.internship_id),'application_received','user:'||v_company::text,true);
  PERFORM realtime.send(jsonb_build_object('application_id',NEW.id,'intern_id',NEW.intern_id),'application_submitted','elaccess:applications',true);
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elaccess_application_submitted_broadcast ON public.elaccess_applications;
CREATE TRIGGER trg_elaccess_application_submitted_broadcast AFTER INSERT ON public.elaccess_applications
FOR EACH ROW EXECUTE FUNCTION public.elaccess_application_submitted_broadcast();

CREATE OR REPLACE FUNCTION public.elaccess_document_verified_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
BEGIN
  IF NEW.verified AND NOT OLD.verified THEN
    PERFORM realtime.send(jsonb_build_object('document_id',NEW.id,'document_type',NEW.document_type),'document_verified','user:'||NEW.user_id::text,true);
  END IF;
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elaccess_document_verified_broadcast ON public.elaccess_documents;
CREATE TRIGGER trg_elaccess_document_verified_broadcast AFTER UPDATE OF verified ON public.elaccess_documents
FOR EACH ROW EXECUTE FUNCTION public.elaccess_document_verified_broadcast();

CREATE OR REPLACE FUNCTION public.elaccess_task_assigned_broadcast() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_intern uuid;
BEGIN
  SELECT intern_id INTO v_intern FROM public.elaccess_placements WHERE id=NEW.placement_id;
  PERFORM realtime.send(jsonb_build_object('task_id',NEW.id,'title',NEW.title),'task_assigned','user:'||v_intern::text,true);
  RETURN NEW;
END $$;
DROP TRIGGER IF EXISTS trg_elaccess_task_assigned_broadcast ON public.elaccess_tasks;
CREATE TRIGGER trg_elaccess_task_assigned_broadcast AFTER INSERT ON public.elaccess_tasks
FOR EACH ROW EXECUTE FUNCTION public.elaccess_task_assigned_broadcast();

-- Webhook fulfillment is transactional and idempotent at the database boundary.
CREATE OR REPLACE FUNCTION public.fulfill_arm_payment(p_payment uuid) RETURNS void
LANGUAGE plpgsql SECURITY DEFINER SET search_path = '' AS $$
DECLARE v_payment public.payments%ROWTYPE; v_course public.elites_courses%ROWTYPE; v_enrollment uuid;
        v_coupon public.elites_coupons%ROWTYPE; v_due numeric(10,2);
BEGIN
  SELECT * INTO v_payment FROM public.payments WHERE id=p_payment AND status='success' FOR UPDATE;
  IF NOT FOUND THEN RAISE EXCEPTION 'successful payment required'; END IF;
  IF v_payment.arm='elites' AND v_payment.purpose='course' THEN
    SELECT * INTO v_course FROM public.elites_courses WHERE id=v_payment.related_id AND status='published' FOR SHARE;
    IF NOT FOUND OR v_course.currency<>v_payment.currency THEN RAISE EXCEPTION 'course payment mismatch'; END IF;
    v_due:=v_course.price;
    IF coalesce(v_payment.metadata->>'coupon_code','')<>'' THEN
      SELECT * INTO v_coupon FROM public.elites_coupons WHERE code=v_payment.metadata->>'coupon_code' FOR UPDATE;
      IF NOT FOUND OR lower(v_coupon.email)<>(SELECT lower(email) FROM auth.users WHERE id=v_payment.user_id)
        OR (v_coupon.redeemed_at IS NOT NULL AND v_coupon.payment_id<>v_payment.id)
        OR (v_coupon.expires_at<=now() AND v_coupon.payment_id IS DISTINCT FROM v_payment.id) THEN RAISE EXCEPTION 'coupon is invalid or expired'; END IF;
      v_due:=round(v_course.price*(100-v_coupon.percent_off)/100.0,2);
    END IF;
    IF v_due<>v_payment.amount THEN RAISE EXCEPTION 'course payment amount mismatch'; END IF;
    INSERT INTO public.elites_enrollments(user_id,course_id,payment_id) VALUES(v_payment.user_id,v_course.id,v_payment.id)
      ON CONFLICT(user_id,course_id) DO NOTHING RETURNING id INTO v_enrollment;
    IF v_enrollment IS NOT NULL THEN
      IF coalesce(v_payment.metadata->>'coupon_code','')<>'' THEN
        UPDATE public.elites_coupons SET redeemed_by=v_payment.user_id,payment_id=v_payment.id,redeemed_at=now() WHERE id=v_coupon.id;
      END IF;
    END IF;
  ELSIF v_payment.arm='elites' AND v_payment.purpose='mentorship_session' THEN
    UPDATE public.elites_mentorship_sessions SET status='confirmed',payment_id=v_payment.id,updated_at=now()
      WHERE id=v_payment.related_id AND learner_id=v_payment.user_id AND status='pending_payment'
        AND amount=v_payment.amount AND currency=v_payment.currency;
    IF NOT FOUND AND NOT EXISTS(SELECT 1 FROM public.elites_mentorship_sessions WHERE id=v_payment.related_id AND payment_id=v_payment.id AND status='confirmed') THEN
      RAISE EXCEPTION 'mentorship payment mismatch';
    END IF;
  ELSIF v_payment.arm='elaccess' AND v_payment.purpose='premium_verification' THEN
    UPDATE public.elaccess_premium_verifications SET status='paid',payment_id=v_payment.id
      WHERE id=v_payment.related_id AND intern_id=v_payment.user_id AND amount=v_payment.amount
        AND currency=v_payment.currency AND status='pending';
    IF NOT FOUND AND NOT EXISTS(SELECT 1 FROM public.elaccess_premium_verifications WHERE id=v_payment.related_id AND payment_id=v_payment.id AND status='paid') THEN
      RAISE EXCEPTION 'premium verification payment mismatch';
    END IF;
  ELSE RAISE EXCEPTION 'unsupported arm payment purpose'; END IF;
END $$;
REVOKE ALL ON FUNCTION public.fulfill_arm_payment(uuid) FROM PUBLIC,anon,authenticated;
GRANT EXECUTE ON FUNCTION public.fulfill_arm_payment(uuid) TO service_role;
