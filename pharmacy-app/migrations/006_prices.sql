BEGIN;
CREATE TABLE hospital_prices (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pharmacy_id uuid NOT NULL REFERENCES pharmacies ON DELETE CASCADE,
  manufacturer text NOT NULL,
  brand_name text NOT NULL,
  generic_name text NOT NULL,
  ptr numeric(12,2) NOT NULL CHECK (ptr >= 0),
  ptc numeric(12,2) NOT NULL CHECK (ptc >= 0)
);
CREATE UNIQUE INDEX price_unique ON hospital_prices (pharmacy_id, lower(manufacturer), lower(brand_name));
ALTER TABLE hospital_prices ENABLE ROW LEVEL SECURITY;
CREATE POLICY own ON hospital_prices TO app_user
  USING (pharmacy_id = current_pharmacy()) WITH CHECK (pharmacy_id = current_pharmacy());
GRANT SELECT, INSERT, UPDATE, DELETE ON hospital_prices TO app_user;
-- Retail pharmacies can never expose prices, whatever rows exist.
CREATE VIEW public_prices AS
  SELECT p.slug, h.manufacturer, h.brand_name, h.generic_name, h.ptr, h.ptc
  FROM hospital_prices h JOIN pharmacies p ON p.id = h.pharmacy_id
  WHERE p.status = 'published' AND p.type = 'hospital';
GRANT SELECT ON public_prices TO public_reader;
COMMIT;
