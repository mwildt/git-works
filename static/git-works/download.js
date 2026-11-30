export async function fetchDownload(url, fallbackFilename) {
    const response = await fetch(url);
    if (!response.ok) {
        let message = `Download fehlgeschlagen (HTTP ${response.status})`;
        try {
            const text = (await response.text()).trim();
            if (text) {
                message = text;
            }
        } catch {
        }
        alert(message);
        return;
    }
    const blob = await response.blob();
    const disposition = response.headers.get('Content-Disposition') || '';
    let filename = fallbackFilename;
    const star = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
    if (star) {
        filename = decodeURIComponent(star[1]);
    } else {
        const plain = /filename="?([^";]+)"?/i.exec(disposition);
        if (plain) {
            filename = plain[1];
        }
    }
    const objectUrl = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = objectUrl;
    anchor.download = filename;
    document.body.appendChild(anchor);
    anchor.click();
    anchor.remove();
    URL.revokeObjectURL(objectUrl);
}
