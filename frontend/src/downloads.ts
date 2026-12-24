import { describe, logToFile } from '@desktop/workspace/logger';

/**
 * Where Go takes a download (`internal/downloads`): its bytes, its name,
 * and whether to open it rather than keep it.
 */
const DOWNLOAD_PATH = '/_busypeople/download';

/**
 * Saves the pages' downloads through Go: the webview saves nothing itself.
 * A link to the page's own data (a blob, a data URL, the app's address)
 * with `download`, clicked or `.click()`ed as web does with a link it never
 * adds to the page, goes to the Downloads folder. A tab opened without an
 * address, which web fills with an export to show, becomes the export
 * opened with the system's app for it.
 */
export function saveDownloadsInGo() {
    const click = HTMLAnchorElement.prototype.click;
    HTMLAnchorElement.prototype.click = function (this: HTMLAnchorElement) {
        if (!download(this)) click.call(this);
    };
    window.addEventListener(
        'click',
        (e) => {
            if (e.defaultPrevented || e.button !== 0) return;
            const target = e.target instanceof Element ? e.target : null;
            const link = target?.closest('a[href][download]');
            if (link instanceof HTMLAnchorElement && download(link)) {
                e.preventDefault();
            }
        },
        true,
    );

    const open = window.open.bind(window);
    window.open = (address, ...rest) =>
        address ? open(address, ...rest) : exportTab();
}

/**
 * Sends a download's link to Go, if it is one of the page's own data:
 * fetched at once, as the page revokes a blob's address right after.
 */
function download(link: HTMLAnchorElement): boolean {
    if (!link.hasAttribute('download') || !own(link.href)) return false;
    const name = link.download || lastSegment(link.href);
    void fetch(link.href)
        .then((res) => res.blob())
        .then((blob) => send(blob, name, false))
        .catch((err: unknown) => {
            logToFile('error', '', `download failed: ${describe(err)}`);
        });
    return true;
}

/**
 * A tab for an export to show: what web writes in it stays here, and the
 * export it is given (its address, or a frame's) opens in the system's app.
 */
function exportTab(): Window {
    const doc = document.implementation.createHTMLDocument('');
    let closed = false;
    const show = (address: string) => {
        if (closed) return;
        closed = true;
        void fetch(address)
            .then((res) => res.blob())
            .then((blob) => send(blob, doc.title || 'export', true))
            .catch((err: unknown) => {
                logToFile('error', '', `export failed: ${describe(err)}`);
            });
    };
    // An HTML export comes in a frame: it would run on the app's origin
    // otherwise.
    new MutationObserver(() => {
        const frame = doc.querySelector('iframe[src]');
        if (frame instanceof HTMLIFrameElement) show(frame.src);
    }).observe(doc, { attributes: true, childList: true, subtree: true });
    const tab = {
        close: () => {
            closed = true;
        },
        get closed() {
            return closed;
        },
        document: doc,
        focus: () => undefined,
        location: {
            get href() {
                return 'about:blank';
            },
            set href(address: string) {
                show(address);
            },
        },
    };
    return tab as unknown as Window;
}

/** Sends a file to Go, to keep in the Downloads folder or to open. */
async function send(blob: Blob, name: string, open: boolean) {
    const query = new URLSearchParams({ name });
    if (open) query.set('open', '1');
    const res = await fetch(`${DOWNLOAD_PATH}?${query.toString()}`, {
        body: blob,
        headers: { 'Content-Type': blob.type || 'application/octet-stream' },
        method: 'POST',
    });
    if (!res.ok) throw new Error(`${res.status} ${await res.text()}`);
}

/** Whether an address is the page's own data, not another site's. */
function own(address: string): boolean {
    try {
        const url = new URL(address, window.location.href);
        return (
            url.protocol === 'blob:' ||
            url.protocol === 'data:' ||
            url.origin === window.location.origin
        );
    } catch {
        return false;
    }
}

/** An address's last path segment, as a file's name: "download" if none. */
function lastSegment(address: string): string {
    try {
        const segment = new URL(address).pathname.split('/').pop();
        return segment ? decodeURIComponent(segment) : 'download';
    } catch {
        return 'download';
    }
}
