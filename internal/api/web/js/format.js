const CERT_WARN_DAYS = 14;

// YYYY-MM-DD HH:MM:SS in UTC
export function formatTimestamp(date) {
    return date.toISOString().replace("T", " ").slice(0, 19);
}

export function formatCertExpiry(iso) {
    const days = Math.floor((new Date(iso) - Date.now()) / 86400000);
    let state = "";
    if (days < 0) {
        state = "down";
    } else if (days < CERT_WARN_DAYS) {
        state = "warn";
    }
    return {
        text: days < 0 ? "Cert: expired" : `Cert: ${days}d`,
        state: state,
    };
}

export function formatUptime(ratio, days) {
    return `Uptime (${days}d): ${(100 * ratio).toFixed(2)}%`;
}

export function formatDuration(ms) {
    return ms + "ms";
}

// Initial render: only 2xx counts as up.
export function statusFromCode(code) {
    return code >= 200 && code <= 299 ? "up" : "down";
}

// Live (SSE) updates: any code from 1 to 399 counts as up.
// This differs from statusFromCode on purpose: behaviour is kept as it was.
export function statusFromEventCode(code) {
    return code > 0 && code < 400 ? "up" : "down";
}
