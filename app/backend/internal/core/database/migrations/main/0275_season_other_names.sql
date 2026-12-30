-- Names a person says Releases give a season ("Big Bang Mission").
ALTER TABLE parts ADD COLUMN other_names TEXT NOT NULL DEFAULT '[]';
