# Library sync design (phone <-> desktop <-> TV)

## What exists today

- **Desktop** (`daze-desktop/core/src/link/mod.rs`, `snapshot.rs`) already syncs with a paired device:
  - pulls `GET /library.json` (only if the pairing allows `mirror_library`): `songs[]`, `liked[{id, at}]`, `playlists[{id, name, songIds[], cover, description, createdAt, isPinned}]`;
  - pushes `POST /changes` with `rows.{song, artist, song_artist_map}`, `plays`, `liked`, `unliked`;
  - keeps a journal of `(song id, time)` events, minimum 90 s between pulls, automatic every 15 min.
- **Phone** (`data/OfflinePlaylists.kt`) has a local store with a built-in "Liked songs" plus user playlists, one JSON file, **but** it only holds device files: every track is keyed by `Song.localUri`, and `create/add/toggleLike` drop anything without one.
- Online likes on the phone live in the YouTube account (rate-song calls), not on the device.
- `LinkRemote` (port 47801) already serves signed requests but has no `/library.json` or `/changes`.

So the gap is one thing: the phone has nowhere to keep a liked or playlisted **online** song, so there is nothing to sync for most music.

## Recommendation

One on-device library, keyed by song id, that works without any account and is the only thing that syncs.

1. **Widen the store key.** `OfflinePlaylists` keys by `Song.id` (YouTube video id for online songs, the existing `localUri` for device files, which stay valid as ids). Existing data migrates in place; stop filtering out songs that lack a `localUri`.
2. **Timestamps for merging.**
   - Likes: per song `{liked: Boolean, at: Long}`; an unlike is a tombstone with a time. Newest time wins per song.
   - Playlists: per playlist `{updatedAt, songIds[]}`; newest `updatedAt` wins as a whole, with deleted playlists kept as tombstones. This matches the desktop, which only stores a creation time per playlist.
3. **Phone serves and accepts the desktop's own format.**
   - `GET /library.json` in `LinkRemote`, same JSON the desktop's `read_json` expects, honouring the pairing's library-sharing permission.
   - `POST /changes` applies `liked`, `unliked`, `plays` and the song rows, then merges as above.
   - Desktop stays the initiator, as today, so no new desktop work beyond testing.
4. **UI.**
   - The heart on any online song toggles the local like (and also the account like when signed in, as a setting, default on).
   - Library tab "Liked songs" shows the local list.
   - Connected devices: "Sync library" per paired device, last-sync time, and a sharing switch.
   - TV is read-only at first (shows the synced Liked songs).
5. **Tests.** Pure merge function (likes and playlists, tombstones, clock skew) in `app/src/test`, plus one signed `/library.json` round trip like `LinkAuthTest`.

## Slices

1. Store rewrite (widen key, migration, timestamps, merge function and tests).
2. `/library.json` and `/changes` in `LinkRemote`, verified with the node controller against the emulator.
3. Heart and Library tab for online songs, Sync button and sharing switch in Connected devices.
4. Real desktop round trip (the one piece I cannot verify without the desktop app running).

## Decisions I need

| Question | Recommendation |
|---|---|
| Should existing YouTube account likes be imported once into the local library? | Yes, one-time, on first sync, only when signed in. After that the two are independent. |
| Does an unlike on one device remove it everywhere? | Yes (tombstones, newest change wins). |
| Sync trigger | Automatic every 15 min while paired devices are on the same Wi-Fi (like desktop), plus a manual button. |
| Playlist conflict when both devices edited the same playlist | Newest edit wins; no per-song merge. Simple, and loses a few edits at worst. |
