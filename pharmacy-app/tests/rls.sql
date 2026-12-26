\set ON_ERROR_STOP on
BEGIN;
INSERT INTO pharmacies (id,slug,type,name,licensed_address,holder_name,holder_address,status) VALUES
 ('00000000-0000-0000-0000-00000000000a','test-a','retail','A','addr','h','addr','published'),
 ('00000000-0000-0000-0000-00000000000b','test-b','retail','B','addr','h','addr','draft');
INSERT INTO licences (pharmacy_id,form_type,licence_number) VALUES
 ('00000000-0000-0000-0000-00000000000b','20','B-1');
INSERT INTO pharmacists (pharmacy_id,name,registration_number) VALUES
 ('00000000-0000-0000-0000-00000000000a','No Consent','R1');

SET LOCAL ROLE app_user;
DO $$ BEGIN
  ASSERT (SELECT count(*) FROM pharmacies) = 0, 'unset tenant sees rows';
END $$;
SET LOCAL app.pharmacy_id = '00000000-0000-0000-0000-00000000000a';
DO $$
DECLARE n int;
BEGIN
  ASSERT (SELECT count(*) FROM pharmacies) = 1, 'A sees other pharmacies';
  ASSERT (SELECT count(*) FROM licences) = 0, 'A reads B licence';
  UPDATE licences SET licence_number = 'x';
  GET DIAGNOSTICS n = ROW_COUNT;
  ASSERT n = 0, 'A updates B licence';
  DELETE FROM licences;
  GET DIAGNOSTICS n = ROW_COUNT;
  ASSERT n = 0, 'A deletes B licence';
  BEGIN
    INSERT INTO licences (pharmacy_id,form_type,licence_number)
    VALUES ('00000000-0000-0000-0000-00000000000b','21','bad');
    RAISE EXCEPTION 'A inserted into B';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
  BEGIN
    UPDATE pharmacies SET status = 'published';
    RAISE EXCEPTION 'owner changed status';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
END $$;

RESET ROLE;
SET LOCAL ROLE public_reader;
DO $$ BEGIN
  ASSERT (SELECT count(*) FROM public_pharmacies WHERE slug LIKE 'test-%') = 1, 'draft visible';
  ASSERT (SELECT count(*) FROM public_licences WHERE slug = 'test-b') = 0, 'draft licence visible';
  ASSERT (SELECT count(*) FROM public_pharmacists WHERE slug = 'test-a') = 0, 'shown without consent';
  BEGIN
    PERFORM 1 FROM pharmacies;
    RAISE EXCEPTION 'public read a base table';
  EXCEPTION WHEN insufficient_privilege THEN NULL;
  END;
END $$;
ROLLBACK;
\echo ALL TESTS PASSED
