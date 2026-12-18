// The DOM is the single source of truth: cards are looked up by their data-url.
export function findCard(url) {
    return document.querySelector(`[data-url="${url}"]`);
}

// a failed check carries no expiry: the last known one is kept on the cert element
export function lastCertExpiry(card) {
    return card.querySelector(".cert-expiry")?.dataset.expiresAt;
}
