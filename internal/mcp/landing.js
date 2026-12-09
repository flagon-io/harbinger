// The landing page's copy button (landing.gohtml): shown only where a script runs, since without one the address is
// selected whole by a click. Inlined, and allowed by its hash.
for (const button of document.querySelectorAll("[data-copy]")) {
  const status = document.getElementById("copied");
  button.hidden = false;
  button.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy);
      button.textContent = "Copied";
      status.textContent = "The address is on your clipboard.";
    } catch {
      status.textContent = "Couldn't copy: select the address and copy it yourself.";
    }
    setTimeout(() => {
      button.textContent = "Copy";
      status.textContent = "";
    }, 2500);
  });
}
