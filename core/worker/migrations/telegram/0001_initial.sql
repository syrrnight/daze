CREATE TABLE IF NOT EXISTS telegram_media (
  id TEXT PRIMARY KEY NOT NULL,
  file_id TEXT NOT NULL,
  file_unique_id TEXT NOT NULL UNIQUE,
  file_size INTEGER NOT NULL DEFAULT 0,
  thumbnail_file_id TEXT,
  title TEXT NOT NULL,
  artist TEXT NOT NULL DEFAULT '',
  album TEXT NOT NULL DEFAULT '',
  caption TEXT NOT NULL DEFAULT '',
  file_name TEXT NOT NULL DEFAULT '',
  mime_type TEXT NOT NULL DEFAULT 'application/octet-stream',
  media_type TEXT NOT NULL CHECK (media_type IN ('audio', 'video')),
  duration REAL NOT NULL DEFAULT 0,
  added_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS telegram_media_added_at ON telegram_media(added_at DESC);
CREATE INDEX IF NOT EXISTS telegram_media_title ON telegram_media(title COLLATE NOCASE);
