import assert from "node:assert/strict";
import test from "node:test";

import { parseByteRange, telegramItemFromMessage, telegramSearchStatement } from "../src/telegram-addon.ts";

test("Telegram audio and forwarded video become searchable media rows", () => {
  const audio = telegramItemFromMessage({
    message_id: 1,
    chat: { id: 7, type: "private" },
    audio: {
      file_id: "audio-id",
      file_unique_id: "audio-unique",
      title: "Night Drive",
      performer: "Artist",
      mime_type: "audio/flac",
      file_name: "night-drive.flac",
      duration: 185,
      file_size: 100,
    },
  }, 1234);
  assert.equal(audio?.media_type, "audio");
  assert.equal(audio?.title, "Night Drive");
  assert.equal(audio?.artist, "Artist");
  assert.equal(audio?.added_at, 1234);

  const video = telegramItemFromMessage({
    message_id: 2,
    chat: { id: 7, type: "private" },
    document: {
      file_id: "video-id",
      file_unique_id: "video-unique",
      mime_type: "video/mp4",
      file_name: "concert.mp4",
    },
    caption: "Live set",
  });
  assert.equal(video?.media_type, "video");
  assert.equal(video?.title, "Live set");
  assert.equal(video?.mime_type, "video/mp4");
});

test("Telegram file parser ignores unsupported documents and duplicate-less files", () => {
  assert.equal(telegramItemFromMessage({
    message_id: 3,
    chat: { id: 7, type: "private" },
    document: { file_id: "doc", file_unique_id: "doc-unique", file_name: "notes.txt" },
  }), null);
  assert.equal(telegramItemFromMessage({
    message_id: 4,
    chat: { id: 7, type: "private" },
    audio: { file_id: "missing-unique" },
  }), null);
});

test("single byte ranges include bounded, open-ended, and suffix ranges", () => {
  assert.deepEqual(parseByteRange("bytes=2-5", 8), { start: 2, end: 5 });
  assert.deepEqual(parseByteRange("bytes=6-", 8), { start: 6, end: 7 });
  assert.deepEqual(parseByteRange("bytes=-3", 8), { start: 5, end: 7 });
  assert.deepEqual(parseByteRange("bytes=0-99", 8), { start: 0, end: 7 });
});

test("invalid, multi-part, and unsatisfiable ranges are rejected", () => {
  assert.equal(parseByteRange("bytes=8-9", 8), null);
  assert.equal(parseByteRange("bytes=0-1,4-5", 8), null);
  assert.equal(parseByteRange("bytes=-0", 8), null);
  assert.equal(parseByteRange("bytes=1-0", 8), null);
  assert.equal(parseByteRange("bytes=0-0", 0), null);
});

test("wildcard Telegram shelves return the newest media without literal-star matching", () => {
  const statement = telegramSearchStatement("*");
  assert.equal(statement.pattern, null);
  assert.match(statement.sql, /ORDER BY added_at DESC LIMIT 50/);
  assert.doesNotMatch(statement.sql, /LIKE/);
});

test("Telegram search escapes SQL LIKE wildcard characters", () => {
  const statement = telegramSearchStatement("100%_real!");
  assert.equal(statement.pattern, "%100!%!_real!!%");
  assert.match(statement.sql, /LIKE \? ESCAPE '!'/);
});
