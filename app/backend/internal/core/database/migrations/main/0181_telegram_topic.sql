-- A Telegram Alert can post into one topic of a group with Topics turned
-- on. thread_id is that topic's number; empty posts to the General topic.
ALTER TABLE alerts ADD COLUMN thread_id TEXT NOT NULL DEFAULT '';
