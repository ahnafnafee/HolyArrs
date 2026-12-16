-- One free space reading a day per Library folder, for the date its disk is full.
CREATE TABLE disk_readings (
	path TEXT NOT NULL,
	day TEXT NOT NULL,
	free_bytes INTEGER NOT NULL,
	PRIMARY KEY (path, day)
) WITHOUT ROWID;
