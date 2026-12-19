-- Find a title's search Jobs by what they searched. Job rows are never
-- trimmed, and the Releases sheet read all of them on every open.
CREATE INDEX jobs_subject ON jobs(kind, json_extract(subject, '$.id'));
