import '@desktop/styles.css';

import { createRoot } from 'react-dom/client';

import { applyTheme } from '@busypeople/ui/hooks/theme/context';

import { CallWindow } from '@desktop/call-window';
import { saveDownloadsInGo } from '@desktop/downloads';
import { keepPageDrops } from '@desktop/drops';
import { FindBar } from '@desktop/find-bar';
import { openLinksInBrowser } from '@desktop/links';
import { watchMediaRefusals } from '@desktop/media';
import { MediaBlockedDialog } from '@desktop/media-blocked-dialog';
import { Shell } from '@desktop/shell';
import { resumeOnWake } from '@desktop/wake';
import { describe, logToFile } from '@desktop/workspace/logger';

// The shell follows the system's light or dark theme, as web does by default.
applyTheme('system');
window
    .matchMedia('(prefers-color-scheme: dark)')
    .addEventListener('change', () => applyTheme('system'));

// Other sites in the system's browser, from every window.
openLinksInBrowser();
// After the links: it takes the tabs opened without an address.
saveDownloadsInGo();
// Files dropped on the page's targets, which Wails' runtime refuses.
keepPageDrops();
// The captures the system refuses, explained (web stays silent).
watchMediaRefusals();
// The live changes missed while the computer slept.
resumeOnWake();

// Errors nothing caught, in the app's log: a workspace not shown fails
// unseen.
window.addEventListener('error', (e) =>
    logToFile('error', '', `uncaught: ${describe(e.error ?? e.message)}`),
);
window.addEventListener('unhandledrejection', (e) =>
    logToFile('error', '', `unhandled rejection: ${describe(e.reason)}`),
);
/** A React error, with the components it happened in. */
const reactError =
    (what: string) => (error: unknown, info: { componentStack?: string }) =>
        logToFile(
            'error',
            '',
            `${what}: ${describe(error)}${info.componentStack ?? ''}`,
        );

// The call window loads the same page: it runs its call instead of the
// shell.
const callWindow =
    new URLSearchParams(window.location.search).get('window') === 'call';
createRoot(document.getElementById('root')!, {
    onCaughtError: reactError('caught by an error boundary'),
    onRecoverableError: reactError('recovered'),
    onUncaughtError: reactError('uncaught in React'),
}).render(
    <>
        {callWindow ? <CallWindow /> : <Shell />}
        {!callWindow && <FindBar />}
        <MediaBlockedDialog />
    </>,
);
