import { updateCard } from "./card.js";
import { statusFromEventCode } from "./format.js";
import { findCard, lastCertExpiry } from "./state.js";

export function startLiveUpdates() {
    const eventSource = new EventSource("/events");

    eventSource.onmessage = (event) => {
        const data = JSON.parse(event.data);

        const card = findCard(data.url);
        if (!card) return; // guard against unknown URLs

        updateCard(card, {
            state: statusFromEventCode(data.status_code),
            statusCode: data.status_code,
            durationMs: data.duration_ms,
            checkedAt: new Date(), // client time, as before
            certExpiresAt: data.cert_expires_at || lastCertExpiry(card),
        });
    };

    eventSource.onerror = (err) => {
        console.error("SSE error:", err);
    };
}
