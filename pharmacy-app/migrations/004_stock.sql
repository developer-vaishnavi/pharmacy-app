BEGIN;
CREATE TABLE stock_items (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pharmacy_id uuid NOT NULL REFERENCES pharmacies ON DELETE CASCADE,
  medicine_name text NOT NULL,
  manufacturer text NOT NULL DEFAULT '',
  quantity int CHECK (quantity >= 0),
  available boolean NOT NULL DEFAULT true
);
CREATE UNIQUE INDEX stock_unique ON stock_items
  (pharmacy_id, lower(medicine_name), lower(manufacturer));
ALTER TABLE stock_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY own ON stock_items TO app_user
  USING (pharmacy_id = current_pharmacy()) WITH CHECK (pharmacy_id = current_pharmacy());
GRANT SELECT, INSERT, UPDATE, DELETE ON stock_items TO app_user;

ALTER TABLE pharmacies ADD COLUMN stock_updated_at timestamptz;
GRANT UPDATE (stock_updated_at) ON pharmacies TO app_user;

-- Quantities are deliberately left out of the public view for now.
CREATE VIEW public_stock AS
  SELECT p.slug, s.medicine_name, s.manufacturer, s.available, p.stock_updated_at
  FROM stock_items s JOIN pharmacies p ON p.id = s.pharmacy_id
  WHERE p.status = 'published';
GRANT SELECT ON public_stock TO public_reader;
COMMIT;
