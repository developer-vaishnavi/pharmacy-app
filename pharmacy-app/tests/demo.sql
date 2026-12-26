INSERT INTO pharmacies (slug,type,name,licensed_address,holder_name,holder_address,status)
VALUES ('demo-store','retail','Demo Medical Store','Noida','Demo','Noida','published')
ON CONFLICT (slug) DO NOTHING;
