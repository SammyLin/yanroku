-- 我的筆記 (notes typed during or after the meeting; summaries take them into account), read-only share links
-- (/s/<token>: the latest summary, the transcript only when share_transcript), and hand-edited summaries.
ALTER TABLE recordings ADD COLUMN notes TEXT;
ALTER TABLE recordings ADD COLUMN share_token TEXT;
ALTER TABLE recordings ADD COLUMN share_transcript INTEGER NOT NULL DEFAULT 0;
CREATE UNIQUE INDEX recordings_share_token ON recordings(share_token) WHERE share_token IS NOT NULL;
ALTER TABLE summaries ADD COLUMN edited_at TEXT;
