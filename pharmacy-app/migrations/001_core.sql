BEGIN;

CREATE ROLE app_user LOGIN;
CREATE ROLE public_reader LOGIN;

CREATE TABLE pharmacies (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  slug text NOT NULL UNIQUE
    CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{1,61}[a-z0-9])$'
           AND slug NOT IN ('www','api','admin','app')),
  type text NOT NULL CHECK (type IN ('retail','hospital')),
  name text NOT NULL,
  licensed_address text NOT NULL,
  holder_name text NOT NULL,
  holder_address text NOT NULL,
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft','published','suspended')),
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE licences (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pharmacy_id uuid NOT NULL REFERENCES pharmacies ON DELETE CASCADE,
  form_type text NOT NULL,
  licence_number text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE pharmacists (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pharmacy_id uuid NOT NULL REFERENCES pharmacies ON DELETE CASCADE,
  name text NOT NULL,
  registration_number text NOT NULL,
  photo_key text,
  consent_at timestamptz,
  consent_withdrawn_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ON licences (pharmacy_id);
CREATE INDEX ON pharmacists (pharmacy_id);

-- The app sets app.pharmacy_id per transaction. Unset means no rows.
CREATE FUNCTION current_pharmacy() RETURNS uuid LANGUAGE sql STABLE AS
  $$ SELECT nullif(current_setting('app.pharmacy_id', true), '')::uuid $$;

ALTER TABLE pharmacies ENABLE ROW LEVEL SECURITY;
ALTER TABLE licences ENABLE ROW LEVEL SECURITY;
ALTER TABLE pharmacists ENABLE ROW LEVEL SECURITY;

CREATE POLICY own ON pharmacies TO app_user
  USING (id = current_pharmacy()) WITH CHECK (id = current_pharmacy());
CREATE POLICY own ON licences TO app_user
  USING (pharmacy_id = current_pharmacy()) WITH CHECK (pharmacy_id = current_pharmacy());
CREATE POLICY own ON pharmacists TO app_user
  USING (pharmacy_id = current_pharmacy()) WITH CHECK (pharmacy_id = current_pharmacy());

-- Owners cannot change slug, type or status themselves.
GRANT SELECT ON pharmacies TO app_user;
GRANT UPDATE (name, licensed_address, holder_name, holder_address) ON pharmacies TO app_user;
GRANT SELECT, INSERT, UPDATE, DELETE ON licences, pharmacists TO app_user;

-- Public pages read only these views: published pharmacies, safe columns.
CREATE VIEW public_pharmacies AS
  SELECT slug, type, name, licensed_address, holder_name, holder_address
  FROM pharmacies WHERE status = 'published';
CREATE VIEW public_licences AS
  SELECT p.slug, l.form_type, l.licence_number
  FROM licences l JOIN pharmacies p ON p.id = l.pharmacy_id
  WHERE p.status = 'published';
CREATE VIEW public_pharmacists AS
  SELECT p.slug, ph.name, ph.registration_number, ph.photo_key
  FROM pharmacists ph JOIN pharmacies p ON p.id = ph.pharmacy_id
  WHERE p.status = 'published'
    AND ph.consent_at IS NOT NULL AND ph.consent_withdrawn_at IS NULL;
GRANT SELECT ON public_pharmacies, public_licences, public_pharmacists TO public_reader;

COMMIT;
