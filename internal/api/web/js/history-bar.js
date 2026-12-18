import { SVG_NS } from "./dom.js";

const colorMap = {
    green: "var(--color-up)",
    red: "var(--color-down)",
    grey: "var(--color-unknown)",
};

export const DEFAULT_LOOKBACK_DAYS = 5; // fallback when the backend value is missing
const BAR_GAP = 0.2; // small gap between bars
const BAR_HEIGHT = "28";

// the last n hour keys, oldest first
// UTC throughout: the backend groups on UTC timestamps, and getHours/setHours
// would land on :30 boundaries in half-hour-offset timezones
function lastHourKeys(n, now) {
    const keys = [];
    for (let i = n - 1; i >= 0; i--) {
        const d = new Date(now);
        d.setUTCHours(d.getUTCHours() - i, 0, 0, 0);
        keys.push(d.toISOString().substring(0, 13));
    }
    return keys;
}

export function createHistoryBar(buckets, lookbackDays = DEFAULT_LOOKBACK_DAYS) {
    const historyHours = lookbackDays * 24;
    // backend already grouped by hour — index them for O(1) lookup per bar
    const byHour = new Map(buckets.map(b => [b.hour, b]));
    const hours = lastHourKeys(historyHours, new Date());

    // for each hour, pick a color
    const colors = hours.map(key => {
        const bucket = byHour.get(key);
        if (!bucket) return colorMap.grey;
        if (bucket.failures > 0) return colorMap.red;
        return colorMap.green;
    });

    // build SVG — each hour is one rect, total width 100%, height 28px
    const rectWidth = 100 / historyHours; // percentage width of each bar

    const svg = document.createElementNS(SVG_NS, "svg");
    svg.setAttribute("width", "100%");
    svg.setAttribute("height", "100%");
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", `Uptime history, last ${lookbackDays} days`);

    hours.forEach((key, index) => {
        const rect = document.createElementNS(SVG_NS, "rect");
        rect.setAttribute("x", `${index * rectWidth}%`);
        rect.setAttribute("width", `${rectWidth - BAR_GAP}%`);
        rect.setAttribute("height", BAR_HEIGHT);
        rect.setAttribute("fill", colors[index]);
        rect.setAttribute("class", "history-entry");
        svg.appendChild(rect);
    });
    return svg;
}
