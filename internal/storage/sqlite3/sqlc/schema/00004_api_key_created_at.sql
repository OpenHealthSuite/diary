ALTER TABLE api_key
ADD COLUMN created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP;

CREATE INDEX api_key_user_id_idx ON api_key (user_id);