-- Partial index for the Turned down list, so count and paged reads
-- read only turned-down releases in display order instead of scanning
-- every release row and parsing verdict JSON twice per page.
CREATE INDEX releases_turned_down ON releases(updated_at DESC, id DESC)
    WHERE state = 'turned_down' OR json_extract(verdict, '$.turned_down_slot_ids') IS NOT NULL;
