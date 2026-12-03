const API_BASE = "http://localhost:8080";
const CHUNK_SIZE = 10 * 1024 * 1024;

const fileInput = document.getElementById("fileInput");
const uploadButton = document.getElementById("uploadButton");
const progressBar = document.getElementById("progressBar");
const statusText = document.getElementById("status");

function setStatus(message) {
  statusText.textContent = message;
}

async function uploadFile(file) {
  const totalChunks = Math.max(1, Math.ceil(file.size / CHUNK_SIZE));
  // Stable per-file key allows the same browser to resume the same upload.
  const key = `eservice-upload:${file.name}:${file.size}:${file.lastModified}`;
  let uploadId = localStorage.getItem(key);
  if (!uploadId) {
    uploadId = `${Date.now()}_${crypto.randomUUID()}`;
    localStorage.setItem(key, uploadId);
  }

  const statusResponse = await fetch(
    `${API_BASE}/upload-status?uploadId=${encodeURIComponent(uploadId)}`
  );
  if (!statusResponse.ok) throw new Error("Could not retrieve upload status");
  const completedCount = Number(await statusResponse.text()) || 0;

  for (let index = completedCount; index < totalChunks; index++) {
    const chunk = file.slice(index * CHUNK_SIZE, Math.min((index + 1) * CHUNK_SIZE, file.size));
    const data = new FormData();
    data.append("chunk", chunk);
    data.append("uploadId", uploadId);
    data.append("chunkIndex", String(index));
    data.append("filename", file.name);
    data.append("totalChunks", String(totalChunks));

    const response = await fetch(`${API_BASE}/upload-chunk`, { method: "POST", body: data });
    if (!response.ok) throw new Error(await response.text());
    progressBar.style.width = `${Math.floor(((index + 1) / totalChunks) * 100)}%`;
    setStatus(`Uploading ${file.name}: ${index + 1}/${totalChunks} chunks`);
  }

  const mergeData = new FormData();
  mergeData.append("uploadId", uploadId);
  mergeData.append("filename", file.name);
  mergeData.append("totalChunks", String(totalChunks));
  const mergeResponse = await fetch(`${API_BASE}/merge-file`, { method: "POST", body: mergeData });
  if (!mergeResponse.ok) throw new Error(await mergeResponse.text());

  localStorage.removeItem(key);
  setStatus(`Upload complete: ${file.name}`);
  return uploadId;
}

uploadButton.addEventListener("click", async () => {
  const file = fileInput.files[0];
  if (!file) {
    setStatus("Choose a file first.");
    return;
  }
  uploadButton.disabled = true;
  progressBar.style.width = "0%";
  try {
    const uploadId = await uploadFile(file);
    const link = document.createElement("a");
    link.href = `${API_BASE}/download?uploadId=${encodeURIComponent(uploadId)}`;
    link.textContent = "Download uploaded file";
    link.rel = "noreferrer";
    statusText.append(" — ", link);
  } catch (error) {
    setStatus(`Upload failed: ${error.message}`);
  } finally {
    uploadButton.disabled = false;
  }
});
