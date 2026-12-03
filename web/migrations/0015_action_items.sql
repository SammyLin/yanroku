-- Action items pulled out of summaries, so open ones can be followed across meetings. Regenerating a summary
-- replaces the recording's open items (done_at IS NULL); done ones stay. summary_id is only provenance.
CREATE TABLE action_items(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  user_id INTEGER NOT NULL,
  recording_id INTEGER NOT NULL REFERENCES recordings(id) ON DELETE CASCADE,
  summary_id INTEGER REFERENCES summaries(id) ON DELETE SET NULL,
  text TEXT NOT NULL,
  owner TEXT,
  due TEXT,
  done_at TEXT,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX action_items_user_done ON action_items(user_id, done_at);
CREATE INDEX action_items_recording ON action_items(recording_id);
