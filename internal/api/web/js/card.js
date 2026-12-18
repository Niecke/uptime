import { el } from "./dom.js";
import {
    formatCertExpiry,
    formatDuration,
    formatTimestamp,
    formatUptime,
    statusFromCode,
} from "./format.js";

// create or refresh the certificate item in a card's meta row
export function setCertExpiry(meta, iso) {
    let certElem = meta.querySelector(".cert-expiry");
    if (!certElem) {
        certElem = el("span");
        meta.appendChild(certElem);
    }
    const { text, state } = formatCertExpiry(iso);
    certElem.className = state ? "cert-expiry " + state : "cert-expiry";
    certElem.textContent = text;
    certElem.title = new Date(iso).toString();
    certElem.dataset.expiresAt = iso;
}

// set the up/down class on the status dot and the status code
function setStatus(card, state) {
    card.querySelector(".status-dot").className = "status-dot " + state;
    card.querySelector(".status-code").className = "status-code " + state;
}

// update an existing card; shared by live (SSE) updates
export function updateCard(card, { state, statusCode, durationMs, checkedAt, certExpiresAt }) {
    setStatus(card, state);
    card.querySelector(".status-code").textContent = statusCode;
    card.querySelector(".duration").textContent = formatDuration(durationMs);
    card.querySelector(".checked-at").textContent = formatTimestamp(checkedAt);
    if (certExpiresAt) {
        setCertExpiry(card.querySelector(".endpoint-meta"), certExpiresAt);
    }
}

export function createCard(endpoint, historySvg, lookbackDays) {
    const card = el("section", "endpoint-card");
    card.dataset.url = endpoint.url;

    const header = el("div", "endpoint-header");
    card.appendChild(header);
    header.appendChild(el("span", "status-dot"));

    const link = el("a", "endpoint-url", endpoint.url);
    link.title = endpoint.url;
    link.href = endpoint.url;
    link.target = "_blank";
    header.appendChild(link);

    const meta = el("div", "endpoint-meta");
    card.appendChild(meta);
    meta.appendChild(el("span", "status-code"));
    meta.appendChild(el("span", "duration"));
    meta.appendChild(el("span", "checked-at"));

    // fill the fields through the same path the live updates use
    updateCard(card, {
        state: statusFromCode(endpoint.status_code),
        statusCode: endpoint.status_code,
        durationMs: endpoint.duration_ms,
        checkedAt: new Date(endpoint.checked_at),
        certExpiresAt: endpoint.cert_expires_at,
    });

    const historyBar = el("div", "history-bar");
    historyBar.appendChild(historySvg);
    card.appendChild(historyBar);

    const range = el("div", "history-range");
    range.appendChild(el("span", "", `${lookbackDays} days ago`));
    range.appendChild(el("span", "", "now"));
    card.appendChild(range);

    card.appendChild(
        el("div", "uptime-percentage", formatUptime(endpoint.uptime, endpoint.uptime_days)),
    );

    return card;
}
