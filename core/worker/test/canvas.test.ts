import { test } from "node:test";
import assert from "node:assert/strict";
import { canvasKey, canvasAsset, canvasTargetFromLink, isMp4, samePasscode, videoIdFromLink } from "../src/canvas.ts";

const ID = "9qnqYL0eNNI";

test("canvas targets share the same four link types as the apps", () => {
  for (const [kind, id] of [["song", ID], ["album", "MPREb_test"], ["artist", "UC123456789"], ["playlist", "PL123"]]) {
    assert.deepEqual(canvasTargetFromLink(`https://daze.icu/open/${kind}/${id}`), { kind, id });
    assert.deepEqual(canvasTargetFromLink(`daze://open/${kind}/${id}`), { kind, id });
    assert.equal(canvasAsset({ kind, id }), kind === "song" ? id : `${kind}/${id}`);
  }
  assert.deepEqual(canvasTargetFromLink("https://music.youtube.com/playlist?list=VLPL123"), { kind: "playlist", id: "PL123" });
  assert.deepEqual(canvasTargetFromLink("https://music.youtube.com/channel/UC123456789"), { kind: "artist", id: "UC123456789" });
  for (const bad of ["http://daze.icu/open/song/" + ID, "https://daze.icu/open/song/" + ID + "/", "https://daze.icu/open//song/" + ID,
    "https://evil@youtube.com/watch?v=" + ID, "https://daze.icu/open/playlist/%2Fsecret"]) {
    assert.equal(canvasTargetFromLink(bad), null, bad);
  }
});

test("song links and bare ids give the video id; anything else is rejected", () => {
  assert.equal(videoIdFromLink(`https://music.youtube.com/watch?v=${ID}&si=abc`), ID);
  assert.equal(videoIdFromLink(`https://www.youtube.com/watch?v=${ID}`), ID);
  assert.equal(videoIdFromLink(`https://youtu.be/${ID}?t=3`), ID);
  assert.equal(videoIdFromLink(`  ${ID} `), ID);
  assert.equal(videoIdFromLink(`https://daze.icu/open/song/${ID}`), ID);
  assert.equal(videoIdFromLink(`https://daze.icu.evil/open/song/${ID}`), null);
  assert.equal(videoIdFromLink(`https://evil@daze.icu/open/song/${ID}`), null);
  assert.equal(videoIdFromLink("https://evil.example/watch?v=9qnqYL0eNNI"), null);
  assert.equal(videoIdFromLink("https://music.youtube.com/watch?v=../../x"), null);
  assert.equal(videoIdFromLink("not a link"), null);
});

test("only real MP4 data passes", () => {
  const mp4 = new Uint8Array([0, 0, 0, 24, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d, 0, 0]);
  assert.equal(isMp4(mp4), true);
  assert.equal(isMp4(new TextEncoder().encode("<html>not a video</html>")), false);
});

test("maintainer passcodes must match exactly; an unset code never matches", async () => {
  assert.equal(await samePasscode("open sesame", "open sesame"), true);
  assert.equal(await samePasscode("open sesam", "open sesame"), false);
  assert.equal(await samePasscode("", ""), false);
  assert.equal(await samePasscode("x".repeat(1025), "open sesame"), false);
});

test("canvas keys normalize title and topic artist names", () => {
  assert.equal(canvasKey("  Falling   Down ", "Lil Peep - Topic"), "falling down|lil peep");
  assert.equal(canvasKey("Björk", "Beyoncé"), "björk|beyoncé");
});
