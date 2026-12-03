-- 問問看 in one folder: only its recordings (subfolders included) go to the runner. NULL = every recording.
ALTER TABLE asks ADD COLUMN folder_id INTEGER;
