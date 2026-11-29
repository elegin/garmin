"use strict";
const promptText = document.querySelector("#prompt-text");
const copyButton = document.querySelector("#copy");
const guideLink = document.querySelector("#guide-url");
const copyStatus = document.querySelector("#copy-status");
if (location.protocol === "https:" || location.protocol === "http:") {
  promptText.value = promptText.value.replace("https://garmin.elegin.com/install.txt", guideLink.href);
}
copyButton.hidden = false;
promptText.addEventListener("input", () => {
  copyStatus.textContent = "";
  copyButton.disabled = !promptText.value.trim();
});
copyButton.addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(promptText.value);
    copyStatus.textContent = "Copied.";
  } catch {
    promptText.focus();
    promptText.select();
    copyStatus.textContent = "Request selected. Use Copy.";
  }
});
