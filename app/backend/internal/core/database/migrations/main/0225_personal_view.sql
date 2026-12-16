-- Personal view: a member sees only their own titles on the Calendar and Coming this week.
ALTER TABLE users ADD COLUMN personal_view INTEGER NOT NULL DEFAULT 0;
