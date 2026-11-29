"use strict";
const promptText = document.querySelector("#prompt-text");
const copyButton = document.querySelector("#copy");
const guideLink = document.querySelector("#guide-url");
if (location.protocol === "https:" || location.protocol === "http:") {
  promptText.value = promptText.value.replace("https://garmin.elegin.com/install.txt", guideLink.href);
}
copyButton.hidden = false;
copyButton.addEventListener("click", async () => {
  const status = document.querySelector("#copy-status");
  try {
    await navigator.clipboard.writeText(promptText.value);
    status.textContent = "Copied.";
  } catch {
    promptText.focus();
    promptText.select();
    status.textContent = "Request selected. Use Copy.";
  }
});
