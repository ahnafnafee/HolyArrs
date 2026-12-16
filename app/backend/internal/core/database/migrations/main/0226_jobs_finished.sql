-- The newest finished Job of a kind, for the Schedules page and the old apps'
-- task list. Without it every read goes through the whole Job history, which
-- is never trimmed. A query uses it only when it names the same three states.
CREATE INDEX jobs_finished ON jobs(kind, id) WHERE state IN ('done', 'failed', 'cancelled');
