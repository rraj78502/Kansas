-- A success story can carry the student's own words, shown on the site and
-- marked up as a review for search engines.
ALTER TABLE students ADD COLUMN quote TEXT NOT NULL DEFAULT '';
