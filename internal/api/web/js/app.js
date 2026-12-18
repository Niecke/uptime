import { fetchEndpoints, fetchHistory, fetchVersion } from "./api.js";
import { createCard } from "./card.js";
import { createHistoryBar } from "./history-bar.js";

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
        return createHistoryBar(data.history);
    } catch (err) {
        console.error("Failed to load history:", err);
        return createHistoryBar([]); // all-grey bar instead of undefined
    }
}

export async function loadEndpoints(main) {
    try {
        const endpoints = await fetchEndpoints();
        const svgs = await Promise.all(endpoints.map(e => loadHistoryBar(e.id)));
        endpoints.forEach((endpoint, i) => {
            main.appendChild(createCard(endpoint, svgs[i]));
        });
    } catch (err) {
        console.error("Failed to load endpoints:", err);
    }
}
