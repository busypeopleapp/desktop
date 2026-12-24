import { Events } from '@wailsio/runtime';

/** Sent by Go when the computer woke up. */
const EVENT_WOKE = 'system:woke';

/**
 * Tells the page it resumed when the computer wakes up, as a browser does for
 * a page it froze: web's realtime client then checks its socket at once and
 * catches up. The webview says nothing of a sleep the window stayed open
 * through.
 */
export function resumeOnWake(): void {
    Events.On(EVENT_WOKE, () => {
        document.dispatchEvent(new Event('resume'));
    });
}
