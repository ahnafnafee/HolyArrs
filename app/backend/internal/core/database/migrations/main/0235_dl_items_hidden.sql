-- A job on a Downloader HolyArrs may only read can be hidden from the
-- Downloads screen (#2547): the Downloader keeps it, HolyArrs stops showing
-- it. The mark goes with the row, which is deleted some days after the
-- Downloader drops the job.
ALTER TABLE dl_items ADD COLUMN hidden_at TEXT;
