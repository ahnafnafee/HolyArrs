-- A Version added for a request line kept as its own copy (a quality the
-- owner added, like 4K) remembers that line, so a later request for the
-- same line finds it and a request for another line does not. Empty is a
-- Version no such request added: the main copy, a 4K copy (told by four_k)
-- or one added by hand.
ALTER TABLE versions ADD COLUMN ask_line TEXT NOT NULL DEFAULT '';
