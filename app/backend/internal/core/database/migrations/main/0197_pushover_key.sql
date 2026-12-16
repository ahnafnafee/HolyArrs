-- A person's own Pushover user key (#1028).
ALTER TABLE user_ask_settings ADD COLUMN pushover_key TEXT NOT NULL DEFAULT '';
