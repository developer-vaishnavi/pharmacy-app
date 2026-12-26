BEGIN;

CREATE TABLE users (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  pharmacy_id uuid NOT NULL REFERENCES pharmacies ON DELETE CASCADE,
  email text NOT NULL UNIQUE,
  phone text NOT NULL UNIQUE CHECK (phone ~ '^[6-9][0-9]{9}$'),
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE sessions (
  token_hash bytea PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  expires_at timestamptz NOT NULL
);
CREATE TABLE otps (
  phone text PRIMARY KEY,
  code_hash bytea NOT NULL,
  expires_at timestamptz NOT NULL,
  attempts int NOT NULL DEFAULT 0
);

-- app_user gets no access to these tables, only to the functions below.
CREATE FUNCTION auth_signup(p_slug text, p_type text, p_name text, p_address text,
  p_holder text, p_holder_address text, p_email text, p_phone text, p_hash text)
RETURNS uuid LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  WITH p AS (
    INSERT INTO pharmacies (slug,type,name,licensed_address,holder_name,holder_address)
    VALUES (p_slug,p_type,p_name,p_address,p_holder,p_holder_address) RETURNING id)
  INSERT INTO users (pharmacy_id,email,phone,password_hash)
  SELECT id, p_email, p_phone, p_hash FROM p RETURNING id
$$;

CREATE FUNCTION auth_by_email(p_email text) RETURNS TABLE (id uuid, hash text)
LANGUAGE sql SECURITY DEFINER SET search_path = public AS
  $$ SELECT id, password_hash FROM users WHERE email = p_email $$;

CREATE FUNCTION auth_save_otp(p_phone text, p_hash bytea) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  INSERT INTO otps (phone,code_hash,expires_at)
  SELECT phone, p_hash, now() + interval '5 minutes' FROM users WHERE phone = p_phone
  ON CONFLICT (phone) DO UPDATE
    SET code_hash = excluded.code_hash, expires_at = excluded.expires_at, attempts = 0
$$;

-- Returns the user id and deletes the code, or NULL. Allows 5 tries.
CREATE FUNCTION auth_check_otp(p_phone text, p_hash bytea) RETURNS uuid
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public AS $$
BEGIN
  UPDATE otps SET attempts = attempts + 1
    WHERE phone = p_phone AND expires_at > now() AND attempts < 5;
  IF NOT FOUND THEN RETURN NULL; END IF;
  DELETE FROM otps WHERE phone = p_phone AND code_hash = p_hash;
  IF NOT FOUND THEN RETURN NULL; END IF;
  RETURN (SELECT id FROM users WHERE phone = p_phone);
END $$;

CREATE FUNCTION auth_new_session(p_hash bytea, p_user uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS
  $$ INSERT INTO sessions VALUES (p_hash, p_user, now() + interval '12 hours') $$;
CREATE FUNCTION auth_session(p_hash bytea) RETURNS uuid
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  SELECT u.pharmacy_id FROM sessions s JOIN users u ON u.id = s.user_id
  WHERE s.token_hash = p_hash AND s.expires_at > now()
$$;
CREATE FUNCTION auth_logout(p_hash bytea) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS
  $$ DELETE FROM sessions WHERE token_hash = p_hash $$;

REVOKE EXECUTE ON ALL FUNCTIONS IN SCHEMA public FROM PUBLIC;
GRANT EXECUTE ON FUNCTION current_pharmacy, auth_signup, auth_by_email, auth_save_otp,
  auth_check_otp, auth_new_session, auth_session, auth_logout TO app_user;

COMMIT;
