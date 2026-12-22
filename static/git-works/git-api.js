export async function apiFetch(url, options = {}) {
    const response = await fetch(url, options);
    if (!response.ok) {
        const message = (await response.text()).trim();
        throw new Error(message || `HTTP ${response.status}`);
    }
    return response;
}

export async function apiJson(url, options = {}) {
    const response = await apiFetch(url, options);
    return response.json();
}

export function postJson(url, body = {}) {
    return apiFetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body)
    });
}
