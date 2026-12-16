-- Partial indexes on the three movie release dates, so Home's Coming soon
-- reads only upcoming dates instead of every title three times.
CREATE INDEX titles_cinema_date ON titles(cinema_date) WHERE cinema_date IS NOT NULL;
CREATE INDEX titles_digital_date ON titles(digital_date) WHERE digital_date IS NOT NULL;
CREATE INDEX titles_physical_date ON titles(physical_date) WHERE physical_date IS NOT NULL;
