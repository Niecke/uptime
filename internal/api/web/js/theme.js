// Default color theme selection
export function applyPreferredTheme() {
    if (window.matchMedia("(prefers-color-scheme: dark)").matches) {
        document.documentElement.dataset.theme = "dark";
    }
}
