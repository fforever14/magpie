// The dot on Plugins in the sidebar. app.js imports this at start, so the
// core doesn't carry it (core_budget_test.go). A plugin's update waits for
// the reader (someone else's plugin, or one pinned; the community's update
// by themselves): Installed under Plugins reads "1 update" in its count's
// place (navSubs, pluginUpdates), and the button's title says what waits.

let ups = "";
const navBtn = () => mode === "window" && document.querySelector('#nav button[data-view="plugins"]');

// the updates waiting, read again on focus, every 15 minutes and when
// plugins.js has changed what is installed
window.renderPluginDot = async () => {
  if (!navBtn()) return;
  const u = await api("plugins/updates").catch(() => null);
  const n = u?.waiting?.length || 0;
  if (pluginUpdates !== n) {
    pluginUpdates = n;
    navSubs();
  }
  ups = n ? t(n === 1 ? "An update for {name} is out" : "Updates for {n} plugins are out", { n, name: u.waiting[0].package }) : "";
  const b = navBtn();
  if (b) {
    b.classList.toggle("has-dot", !!ups);
    if (ups) b.title = ups;
    else b.removeAttribute("title");
  }
};

renderPluginDot();
window.addEventListener("focus", () => renderPluginDot());
setInterval(() => renderPluginDot(), 15 * 60 * 1000);
