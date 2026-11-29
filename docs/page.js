"use strict";
const promptText = document.querySelector("#prompt-text");
const copyButton = document.querySelector("#copy");
const guideLink = document.querySelector("#guide-url");
if (location.protocol === "https:" || location.protocol === "http:") {
  guideLink.textContent = guideLink.href;
}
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
