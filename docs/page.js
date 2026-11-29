"use strict";
const guide = new URL("install.txt", location.href);
const promptText = document.querySelector("#prompt-text");
const copyButton = document.querySelector("#copy");
promptText.textContent = "Help me install Garmin Activities for this desktop app using " + guide.href + ". Verify the download and walk me through setup.";
copyButton.hidden = false;
copyButton.addEventListener("click", async () => {
  const status = document.querySelector("#copy-status");
  try {
    await navigator.clipboard.writeText(promptText.textContent);
    status.textContent = "Copied.";
  } catch {
    const range = document.createRange();
    range.selectNodeContents(promptText);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    status.textContent = "Prompt selected. Use Copy.";
  }
});
