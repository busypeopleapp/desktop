import { Browser } from '@wailsio/runtime';

/** The schemes the system opens: other sites, mail, phone numbers. */
const EXTERNAL = new Set(['http:', 'https:', 'mailto:', 'tel:']);

/**
 * Opens other sites in the system's browser: the webview ignores web's
 * links to a new tab (`target="_blank"`, `window.open`), and would leave
 * the app's page for any other. A link a page handled itself (its click
 * prevented) and the app's own addresses are left alone, as is
 * `window.open` without an address (a tab the page writes in).
 */
export function openLinksInBrowser() {
    window.addEventListener('click', (e) => {
        if (e.defaultPrevented || e.button !== 0) return;
        const target = e.target instanceof Element ? e.target : null;
        const link = target?.closest('a[href]');
        if (!(link instanceof HTMLAnchorElement)) return;
        const url = external(link.href);
        if (!url) return;
        e.preventDefault();
        void Browser.OpenURL(url);
    });

    const open = window.open.bind(window);
    window.open = (address, ...rest) => {
        const url = address ? external(String(address)) : undefined;
        if (!url) return open(address, ...rest);
        void Browser.OpenURL(url);
        return null;
    };
}

/** The address, if the system should open it: not the app's own. */
function external(address: string): string | undefined {
    let url: URL;
    try {
        url = new URL(address, window.location.href);
    } catch {
        return undefined;
    }
    if (!EXTERNAL.has(url.protocol)) return undefined;
    if (url.origin === window.location.origin) return undefined;
    return url.href;
}
