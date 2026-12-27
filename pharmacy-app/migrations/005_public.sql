CREATE OR REPLACE VIEW public_stock AS
  SELECT p.slug, s.medicine_name, s.manufacturer, s.available, p.stock_updated_at, s.quantity
  FROM stock_items s JOIN pharmacies p ON p.id = s.pharmacy_id
  WHERE p.status = 'published';
