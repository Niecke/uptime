import { loadEndpoints, loadVersion } from "./js/app.js";
import { clearChildren } from "./js/dom.js";
import { startLiveUpdates } from "./js/events.js";
import { applyPreferredTheme } from "./js/theme.js";

applyPreferredTheme();
await loadVersion();

const main = document.querySelector("#main");
clearChildren(main);
loadEndpoints(main);
startLiveUpdates();
