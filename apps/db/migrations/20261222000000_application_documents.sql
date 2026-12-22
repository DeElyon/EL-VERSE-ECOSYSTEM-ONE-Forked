-- Application document metadata for internship and career reviews.
ALTER TABLE public.elaccess_documents
  DROP CONSTRAINT IF EXISTS elaccess_documents_document_type_check;
ALTER TABLE public.elaccess_documents
  ADD CONSTRAINT elaccess_documents_document_type_check
  CHECK (document_type IN (
    'ssce','degree_enrollment','degree_certificate','skill_portfolio',
    'skill_certificate','skill_github','business_registration','cv',
    'application_letter'
  ));

-- The base recruitment migration creates this table. IF EXISTS also lets this
-- migration be applied safely in installations where recruitment is not enabled.
ALTER TABLE IF EXISTS public.ecosystem_job_applications
  ADD COLUMN IF NOT EXISTS application_letter_key text;

INSERT INTO storage.buckets(id,name,public)
VALUES('ecosystem-resumes','ecosystem-resumes',false)
ON CONFLICT(id) DO UPDATE SET public=false;
