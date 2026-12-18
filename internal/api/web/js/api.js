// Like before, response.ok is not checked: a non-2xx JSON body is still parsed.
async function getJSON(path) {
    const response = await fetch(path);
    return response.json();
}

export const fetchVersion = () => getJSON("/version");
export const fetchEndpoints = () => getJSON("/endpoints");
export const fetchHistory = (id) => getJSON("/endpoints/" + id + "/history");
