-- PhotoBag schema v8: generation runs that can be finished later.

-- The key of the random seeds the run chose, so that finishing it makes the
-- images it would have made ('' for runs from before v8), and the prompts
-- that have no outcome yet (a JSON list of their numbers).
ALTER TABLE generation_runs ADD COLUMN seed_key TEXT NOT NULL DEFAULT '';
ALTER TABLE generation_runs ADD COLUMN todo     TEXT NOT NULL DEFAULT '[]';
