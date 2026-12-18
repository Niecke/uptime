export const SVG_NS = "http://www.w3.org/2000/svg";

// create an element with an optional class name and text content
export function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
}

export function clearChildren(node) {
    while (node.lastElementChild) {
        node.removeChild(node.lastElementChild);
    }
}
