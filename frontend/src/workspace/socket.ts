import type { IWebSocketLike } from '@busypeople/lib/realtime/client';

import { Sockets as sockets } from '@bindings/realtime';
import type { Workspace } from '@bindings/shell/models';
import { Events } from '@wailsio/runtime';

/** Sent by Go when a socket opened: `{ id }`. */
const EVENT_OPEN = 'realtime:open';
/** Sent by Go for each frame: `{ id, data }`. */
const EVENT_MESSAGE = 'realtime:message';
/** Sent by Go when a socket closed, or failed to open: `{ id, code, reason }`. */
const EVENT_CLOSE = 'realtime:close';

/** A close that never happened in the socket: it failed to open. */
const CLOSE_ABNORMAL = 1006;

type SocketEvent = { data: unknown };

/**
 * Opens a workspace's realtime sockets through Go: a server takes them
 * only from its workspaces' addresses, which the app's page (wails://) is
 * not. Go opens them as the workspace's page would, and relays the frames.
 */
export function desktopSocket(ws: Workspace): (url: string) => IWebSocketLike {
    return (url) => new DesktopSocket(ws.id, url);
}

/** A realtime socket that Go holds, as web's client uses a WebSocket. */
class DesktopSocket implements IWebSocketLike {
    onclose: ((event: { code: number; reason?: string }) => void) | null = null;
    onerror: ((event: unknown) => void) | null = null;
    onmessage: ((event: { data: unknown }) => void) | null = null;
    onopen: ((event: unknown) => void) | null = null;

    private ended = false;
    private readonly id = crypto.randomUUID();
    private readonly off: (() => void)[];

    constructor(workspace: string, url: string) {
        // Listening before Go may send anything.
        this.off = [
            Events.On(EVENT_OPEN, (e: SocketEvent) => {
                if (this.mine(e)) this.onopen?.({});
            }),
            Events.On(EVENT_MESSAGE, (e: SocketEvent) => {
                const data = this.mine(e);
                if (data) this.onmessage?.({ data: data.data });
            }),
            Events.On(EVENT_CLOSE, (e: SocketEvent) => {
                const data = this.mine(e);
                if (data)
                    this.end(Number(data.code), String(data.reason ?? ''));
            }),
        ];
        sockets.Open(this.id, workspace, url).catch((err: unknown) => {
            this.onerror?.(err);
            this.end(CLOSE_ABNORMAL, '');
        });
    }

    close(code = 1000, reason = ''): void {
        if (this.ended) return;
        void sockets.Close(this.id, code, reason);
    }

    send(data: string): void {
        if (this.ended) return;
        sockets.Send(this.id, data).catch((err: unknown) => {
            this.onerror?.(err);
        });
    }

    /** The socket closed: the page hears it once, then nothing more. */
    private end(code: number, reason: string) {
        if (this.ended) return;
        this.ended = true;
        for (const off of this.off) off();
        this.onclose?.({ code, reason });
    }

    /** The event's data when it is this socket's. */
    private mine(e: SocketEvent): Record<string, unknown> | null {
        const data = e.data as Record<string, unknown> | null;
        return !this.ended && data?.id === this.id ? data : null;
    }
}
