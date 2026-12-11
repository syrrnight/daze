import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { runInNewContext } from "node:vm";
import { test } from "node:test";

const providerIds = ["tidal", "monochrome", "arcod", "qobuz", "netease", "deezer", "archive"];
const script = await readFile(new URL("../audio-pipeline.js", import.meta.url), "utf8");

test("a failed Multi Source health check is shown for every resolver", async () => {
  const statuses = new Map(providerIds.map((id) => [id, { textContent: "Checking…", dataset: {} }]));
  const rows = [...statuses].map(([id, status]) => ({
    dataset: { provider: id },
    querySelector: () => status,
  }));
  const checked = { textContent: "" };
  const document = {
    querySelectorAll: () => rows,
    getElementById: (id) => id === "pipeline-checked" ? checked : { addEventListener() {}, disabled: false },
  };
  const payload = {
    checkedAt: "2026-12-10T12:00:00.000Z",
    multiSource: { ok: false, failure: "HTTP 502", providers: [] },
    internetArchive: { ok: true, detail: "Available" },
  };

  runInNewContext(script, {
    document,
    fetch: async () => new Response(JSON.stringify(payload)),
    Map,
    Date,
    Number,
  });
  await new Promise((resolve) => setImmediate(resolve));

  for (const id of providerIds.filter((provider) => provider !== "archive")) {
    assert.equal(statuses.get(id).textContent, "HTTP 502");
    assert.equal(statuses.get(id).dataset.state, "problem");
  }
  assert.equal(statuses.get("archive").textContent, "Available");
  assert.match(checked.textContent, /Live status checked/);
});
