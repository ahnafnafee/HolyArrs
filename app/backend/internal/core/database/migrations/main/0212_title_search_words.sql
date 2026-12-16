-- #1978: extra search words saved on a Title, used by automatic search.
ALTER TABLE titles ADD COLUMN search_words TEXT NOT NULL DEFAULT '[]';
-- The saved words the metadata source doesn't list; only these leave aliases
-- when the owner removes a word.
ALTER TABLE titles ADD COLUMN search_added TEXT NOT NULL DEFAULT '[]';
