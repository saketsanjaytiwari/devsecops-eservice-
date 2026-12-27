// Local development calls the API on port 8080; a deployment serves both from one origin.
const IS_LOCAL = ["localhost", "127.0.0.1"].includes(window.location.hostname)
  && window.location.port === "5500";
const API_BASE = IS_LOCAL ? "http://localhost:8080" : window.location.origin;
const CHUNK_SIZE = 10 * 1024 * 1024;

const fileInput = document.getElementById("fileInput");
const browseButton = document.getElementById("browseButton");
const dropZone = document.getElementById("dropZone");
const selectedFilePanel = document.getElementById("selectedFile");
const fileNameText = document.getElementById("fileName");
const fileSizeText = document.getElementById("fileSize");
const detailFileName = document.getElementById("detailFileName");
const removeFileButton = document.getElementById("removeFileButton");
const uploadButton = document.getElementById("uploadButton");
const progressBar = document.getElementById("progressBar");
const progressTrack = document.getElementById("progressTrack");
const progressPercent = document.getElementById("progressPercent");
const progressDetail = document.getElementById("progressDetail");
const chunkDetail = document.getElementById("chunkDetail");
const statusText = document.getElementById("status");
const downloadArea = document.getElementById("downloadArea");

let selectedFile = null;

if (!IS_LOCAL) {
  const healthLink = document.getElementById("healthLink");
  healthLink.href = `${API_BASE}/health`;
  healthLink.textContent = healthLink.href;
  document.querySelector(".environment-label").textContent = "CLOUD PROTOTYPE";
  document.querySelector(".connection-help").textContent = "Open the health endpoint to check whether the Go server is responding.";
}

function formatBytes(bytes) {
  if (bytes === 0) return "0 Bytes";
  const units = ["Bytes", "KB", "MB", "GB", "TB"];
  const index = Math.min(Math.floor(Math.log(bytes) / Math.log(1024)), units.length - 1);
  return `${(bytes / Math.pow(1024, index)).toFixed(index === 0 ? 0 : 2)} ${units[index]}`;
}

function setStatus(message) {
  statusText.textContent = message;
}

function setProgress(percent, detail) {
  const safePercent = Math.max(0, Math.min(100, percent));
  progressBar.style.width = `${safePercent}%`;
  progressPercent.textContent = `${Math.round(safePercent)}%`;
  progressTrack.setAttribute("aria-valuenow", String(Math.round(safePercent)));
  if (detail) progressDetail.textContent = detail;
}

function showSelectedFile(file) {
  selectedFile = file;
  fileNameText.textContent = file.name;
  fileSizeText.textContent = formatBytes(file.size);
  detailFileName.textContent = file.name;
  selectedFilePanel.hidden = false;
  uploadButton.disabled = false;
  downloadArea.hidden = true;
  setProgress(0, `${formatBytes(file.size)} selected`);
  chunkDetail.textContent = `${Math.max(1, Math.ceil(file.size / CHUNK_SIZE))} chunks · 10 MiB each`;
  setStatus("File ready to upload");
}

function clearSelectedFile() {
  selectedFile = null;
  fileInput.value = "";
  selectedFilePanel.hidden = true;
  fileNameText.textContent = "No file selected";
  fileSizeText.textContent = "—";
  detailFileName.textContent = "None";
  uploadButton.disabled = true;
  downloadArea.hidden = true;
  setProgress(0, "No active transfer");
  chunkDetail.textContent = "10 MiB chunks";
  setStatus("Waiting for a file");
}

function acceptFiles(fileList) {
  const file = fileList && fileList[0];
  if (!file) return;
  showSelectedFile(file);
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
  const startingCount = Math.min(completedCount, totalChunks);

  if (startingCount > 0) {
    setProgress((startingCount / totalChunks) * 100, `${startingCount} of ${totalChunks} chunks already recorded`);
  }

  for (let index = startingCount; index < totalChunks; index++) {
    const chunk = file.slice(index * CHUNK_SIZE, Math.min((index + 1) * CHUNK_SIZE, file.size));
    const data = new FormData();
    data.append("chunk", chunk);
    data.append("uploadId", uploadId);
    data.append("chunkIndex", String(index));
    data.append("filename", file.name);
    data.append("totalChunks", String(totalChunks));

    const response = await fetch(`${API_BASE}/upload-chunk`, { method: "POST", body: data });
    if (!response.ok) throw new Error(await response.text());

    const completed = index + 1;
    setProgress((completed / totalChunks) * 100, `${formatBytes(Math.min(completed * CHUNK_SIZE, file.size))} of ${formatBytes(file.size)} transferred`);
    setStatus(`Uploading · chunk ${completed} of ${totalChunks}`);
  }

  setStatus("Finalising file on the server…");
  const mergeData = new FormData();
  mergeData.append("uploadId", uploadId);
  mergeData.append("filename", file.name);
  mergeData.append("totalChunks", String(totalChunks));
  const mergeResponse = await fetch(`${API_BASE}/merge-file`, { method: "POST", body: mergeData });
  if (!mergeResponse.ok) throw new Error(await mergeResponse.text());

  localStorage.removeItem(key);
  setProgress(100, `${formatBytes(file.size)} transferred`);
  setStatus("Upload completed successfully");
  return uploadId;
}

browseButton.addEventListener("click", () => fileInput.click());
dropZone.addEventListener("click", (event) => {
  if (event.target.closest("button")) return;
  fileInput.click();
});
dropZone.addEventListener("keydown", (event) => {
  if (event.key === "Enter" || event.key === " ") {
    event.preventDefault();
    fileInput.click();
  }
});
fileInput.addEventListener("change", () => acceptFiles(fileInput.files));
removeFileButton.addEventListener("click", clearSelectedFile);

["dragenter", "dragover"].forEach((eventName) => {
  dropZone.addEventListener(eventName, (event) => {
    event.preventDefault();
    dropZone.classList.add("drag-over");
  });
});
["dragleave", "drop"].forEach((eventName) => {
  dropZone.addEventListener(eventName, (event) => {
    event.preventDefault();
    dropZone.classList.remove("drag-over");
  });
});
dropZone.addEventListener("drop", (event) => acceptFiles(event.dataTransfer.files));

uploadButton.addEventListener("click", async () => {
  if (!selectedFile) {
    setStatus("Choose a file first.");
    return;
  }

  uploadButton.disabled = true;
  browseButton.disabled = true;
  removeFileButton.disabled = true;
  downloadArea.hidden = true;
  setProgress(0, "Preparing transfer…");

  try {
    const uploadId = await uploadFile(selectedFile);
    const link = document.createElement("a");
    link.href = `${API_BASE}/download?uploadId=${encodeURIComponent(uploadId)}`;
    link.textContent = "Download completed file";
    link.rel = "noreferrer";
    downloadArea.replaceChildren(document.createTextNode("Your file is ready. "), link);
    downloadArea.hidden = false;
  } catch (error) {
    setStatus(`Upload failed: ${error.message}`);
  } finally {
    uploadButton.disabled = false;
    browseButton.disabled = false;
    removeFileButton.disabled = false;
  }
});
