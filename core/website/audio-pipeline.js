const statusById = new Map([
  ...[...document.querySelectorAll("[data-provider]")].map((row) => [row.dataset.provider, row.querySelector("[data-provider-status]")]),
]);

function setStatus(id, label, state) {
  const element = statusById.get(id);
  if (!element) return;
  element.textContent = label;
  element.dataset.state = state;
}

function paintStatus(data) {
  const providers = data.multiSource?.providers ?? [];
  const reported = new Set();
  if (data.multiSource?.ok) {
    for (const provider of providers) {
      reported.add(provider.id);
      if (provider.configured === false) {
        setStatus(provider.id, "Not configured", "not-configured");
      } else if (provider.reachable) {
        const latency = Number.isFinite(provider.latencyMs) ? ` · ${provider.latencyMs} ms` : "";
        setStatus(provider.id, `Available${latency}`, "ready");
      } else {
        setStatus(provider.id, provider.failure || "Unavailable", "problem");
      }
    }
    for (const id of statusById.keys()) {
      if (id !== "archive" && !reported.has(id)) setStatus(id, "No health result", "problem");
    }
  } else {
    const failure = data.multiSource?.failure || "Daze Multi Source unavailable";
    for (const id of statusById.keys()) {
      if (id !== "archive") setStatus(id, failure, "problem");
    }
  }
  const archive = data.internetArchive;
  if (archive?.ok) {
    setStatus("archive", archive.detail || "Available", "ready");
  } else {
    setStatus("archive", archive?.detail || "Unavailable", "problem");
  }
  const checked = document.getElementById("pipeline-checked");
  if (checked) {
    checked.textContent = data.checkedAt
      ? `Live status checked ${new Date(data.checkedAt).toLocaleString()}.`
      : "Live status updated.";
  }
}

async function refreshPipelineStatus() {
  const button = document.getElementById("pipeline-refresh");
  if (button) button.disabled = true;
  try {
    const response = await fetch("/api/audio-pipeline/status", { cache: "no-store" });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    paintStatus(await response.json());
  } catch {
    for (const id of statusById.keys()) setStatus(id, "Status unavailable", "problem");
    const checked = document.getElementById("pipeline-checked");
    if (checked) checked.textContent = "Live status is temporarily unavailable.";
  } finally {
    if (button) button.disabled = false;
  }
}

document.getElementById("pipeline-refresh")?.addEventListener("click", refreshPipelineStatus);
refreshPipelineStatus();
