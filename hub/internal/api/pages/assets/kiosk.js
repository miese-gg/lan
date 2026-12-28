// Loads this page again every ten seconds and shows its new content, without flickering. While the
// hub can't be reached, the last content stays visible.
const state = document.getElementById("state");

async function refresh() {
  try {
    const response = await fetch(location.href, { signal: AbortSignal.timeout(8000) });
    if (response.status === 403) return location.reload(); // The link was replaced.
    if (!response.ok) throw new Error(`status ${response.status}`);
    const page = new DOMParser().parseFromString(await response.text(), "text/html");
    const next = page.querySelector("main");
    const shown = document.querySelector("main");
    if (next.innerHTML !== shown.innerHTML) shown.replaceWith(next);
    show(true);
  } catch {
    show(false);
  }
}

function show(online) {
  state.textContent = online ? "HUB ONLINE" : "HUB OFFLINE";
  document.body.classList.toggle("offline", !online);
}

setInterval(refresh, 10000);
