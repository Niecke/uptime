import { fetchEndpoints, fetchHistory, fetchVersion } from "./api.js";
import { createCard } from "./card.js";
import { createHistoryBar, DEFAULT_LOOKBACK_DAYS } from "./history-bar.js";

// Provide the version and git_hash from backend
export async function loadVersion() {
    try {
        const info = await fetchVersion();
        document.querySelector("#version").textContent = `${info.version} (${info.git_hash})`;
    } catch (err) {
        console.error("Failed to load version.", err);
    }
}

async function loadHistoryBar(endpointID) {
    try {
        const data = await fetchHistory(endpointID);
        const days = data.lookback_days || DEFAULT_LOOKBACK_DAYS;
        return { svg: createHistoryBar(data.history, days), days };
    } catch (err) {
        console.error("Failed to load history:", err);
        // all-grey bar instead of undefined
        return { svg: createHistoryBar([], DEFAULT_LOOKBACK_DAYS), days: DEFAULT_LOOKBACK_DAYS };
    }
}

export async function loadEndpoints(main) {
    try {
        const endpoints = await fetchEndpoints();
        const bars = await Promise.all(endpoints.map(e => loadHistoryBar(e.id)));
        endpoints.forEach((endpoint, i) => {
            main.appendChild(createCard(endpoint, bars[i].svg, bars[i].days));
        });
    } catch (err) {
        console.error("Failed to load endpoints:", err);
    }
}
