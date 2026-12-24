import type { HTTPAdapter } from '@busypeople/lib/http/logged-axios';
import type {
    ISessionSource,
    ISourceSession,
    ITransport,
} from '@busypeople/ui/hooks/transport/context';

import { Shell as shell } from '@bindings/shell';
import type { Workspace } from '@bindings/shell/models';
import { desktopSecrets } from '@desktop/workspace/secrets';
import { desktopSocket } from '@desktop/workspace/socket';
import { desktopVision } from '@desktop/workspace/vision';
import { Events } from '@wailsio/runtime';
import {
    AxiosError,
    AxiosHeaders,
    type AxiosResponse,
    CanceledError,
    getAdapter,
    type InternalAxiosRequestConfig,
} from 'axios';

/** Sent by Go with the workspace's id: a new session (signed in, refreshed). */
const EVENT_SESSION = 'workspace:session';
/** Sent by Go with the workspace's id: its session ended. */
const EVENT_SIGNED_OUT = 'workspace:signed-out';

/**
 * How a workspace's pages reach its server: every request goes through Go,
 * which adds the session's token and takes it out of the answers; the
 * session is Go's, the page never holds its token. The end-to-end
 * encryption secrets are Go's too, sealed with a key in the keychain, and
 * so are the realtime sockets, which the servers refuse from the page. Go
 * tells the servers when the user is idle, from the system's input and
 * lock (the page only sees its own window), and finds the person and the
 * face for the camera's effects. The page isn't on the workspace's address,
 * so security keys, passkeys and providers work in the system browser only:
 * there the user adds and links them, and confirms it is them.
 */
export function desktopTransport(ws: Workspace): ITransport {
    return {
        adapter: desktopAdapter(ws),
        authInBrowser: true,
        callVision: desktopVision,
        createSocket: desktopSocket(ws),
        reportsIdle: true,
        secrets: desktopSecrets,
        session: desktopSession(ws),
    };
}

/** Sends the API requests of a workspace's pages through Go. */
function desktopAdapter(ws: Workspace): HTTPAdapter {
    // The requests for elsewhere (files on a storage's signed address…) go
    // as the browser sends them.
    const browser = getAdapter(['fetch', 'xhr']);

    return async (config) => {
        const url = new URL(
            config.baseURL && !/^https?:/.test(config.url ?? '')
                ? `${config.baseURL.replace(/\/+$/, '')}/${(config.url ?? '').replace(/^\/+/, '')}`
                : (config.url ?? ''),
        );
        appendParams(url, config);
        const api = ws.api.replace(/\/+$/, '');
        if (!url.href.startsWith(`${api}/`)) return browser(config);

        const { body, contentType } = await encodeBody(
            config.method ?? 'get',
            config.data,
        );
        const headers = AxiosHeaders.from(config.headers).normalize(false);
        if (contentType) headers.setContentType(contentType);
        const sent: Record<string, string> = {};
        for (const [name, value] of Object.entries(headers.toJSON(true))) {
            if (value !== undefined && value !== null) {
                sent[name] = String(value);
            }
        }

        if (config.signal?.aborted) throw new CanceledError(undefined, config);
        const call = shell.Request(ws.id, {
            body: body && toBase64(body),
            headers: sent,
            method: (config.method ?? 'get').toUpperCase(),
            path: url.href.slice(api.length),
        });
        const abort = () => void call.cancel();
        config.signal?.addEventListener?.('abort', abort);

        let res;
        try {
            res = await call;
        } catch (error) {
            if (config.signal?.aborted)
                throw new CanceledError(undefined, config);
            throw new AxiosError(
                error instanceof Error ? error.message : String(error),
                AxiosError.ERR_NETWORK,
                config,
            );
        } finally {
            config.signal?.removeEventListener?.('abort', abort);
        }

        const bytes = fromBase64(res.body ?? '');
        const response: AxiosResponse = {
            config,
            data: decodeBody(bytes, config, res.headers?.['content-type']),
            headers: AxiosHeaders.from(
                (res.headers ?? {}) as Record<string, string>,
            ),
            request: {},
            status: res.status,
            statusText: '',
        };
        const valid = config.validateStatus ?? ((s: number) => s < 300);
        if (!valid(res.status)) {
            throw new AxiosError(
                `Request failed with status code ${res.status}`,
                res.status >= 500
                    ? AxiosError.ERR_BAD_RESPONSE
                    : AxiosError.ERR_BAD_REQUEST,
                config,
                null,
                response,
            );
        }
        return response;
    };
}

/** The workspace's session, which Go holds. */
function desktopSession(ws: Workspace): ISessionSource {
    const signedIn = async () =>
        ((await shell.Workspaces()) ?? []).some(
            (w) => w.id === ws.id && w.signedIn,
        );

    return {
        current: async () => {
            if (!(await signedIn())) return null;
            const res = await shell.Request(ws.id, {
                body: null,
                headers: { accept: 'application/json' },
                method: 'GET',
                path: '/sessions',
            });
            if (res.status === 401) return null;
            if (res.status !== 200) {
                throw new Error(`reading the session: ${res.status}`);
            }
            return JSON.parse(
                new TextDecoder().decode(fromBase64(res.body ?? '')),
            ) as ISourceSession;
        },
        expire: () => void shell.Expire(ws.id),
        // In the system browser, with every method it has; Go then trades
        // its code for the session it holds. Fails at once on a server too
        // old to do it: the password and the authenticator app stay.
        reauth: () => shell.Reauth(ws.id),
        refresh: () => shell.Refresh(ws.id),
        signIn: async () => {
            // Resolves once signed in, the session then coming through
            // subscribe: the page only waits for the browser to open.
            void shell.SignIn(ws.id).catch(() => {});
            await Promise.resolve();
        },
        signOut: () => shell.SignOut(ws.id),
        subscribe: (listener) => {
            const mine = (event: { data: unknown }) => {
                if (event.data === ws.id) listener();
            };
            const offSession = Events.On(EVENT_SESSION, mine);
            const offSignedOut = Events.On(EVENT_SIGNED_OUT, mine);
            return () => {
                offSession();
                offSignedOut();
            };
        },
    };
}

/** Adds the request's params to its address, as axios would. */
function appendParams(url: URL, config: InternalAxiosRequestConfig) {
    const params: unknown = config.params;
    if (!params) return;
    if (params instanceof URLSearchParams) {
        params.forEach((v, k) => url.searchParams.append(k, v));
        return;
    }
    for (const [key, value] of Object.entries(params)) {
        if (value === undefined || value === null) continue;
        for (const v of Array.isArray(value) ? value : [value]) {
            url.searchParams.append(
                key,
                v instanceof Date ? v.toISOString() : String(v),
            );
        }
    }
}

/**
 * The request's body as bytes, whatever axios holds (a string of JSON, a
 * form, a file…), and the content type a form or file brings.
 */
async function encodeBody(
    method: string,
    data: unknown,
): Promise<{ body: null | Uint8Array; contentType?: string }> {
    if (data === undefined || data === null) return { body: null };
    if (typeof data === 'string') {
        return { body: new TextEncoder().encode(data) };
    }
    if (data instanceof ArrayBuffer) return { body: new Uint8Array(data) };
    if (ArrayBuffer.isView(data)) {
        return {
            body: new Uint8Array(data.buffer, data.byteOffset, data.byteLength),
        };
    }
    // A form, a file, URL parameters: the browser encodes them.
    const req = new Request('http://localhost/', {
        body: data as BodyInit,
        method: method.toUpperCase(),
    });
    return {
        body: new Uint8Array(await req.arrayBuffer()),
        contentType: req.headers.get('content-type') ?? undefined,
    };
}

/** The answer's body as the request asked for it. */
function decodeBody(
    bytes: Uint8Array,
    config: InternalAxiosRequestConfig,
    contentType?: string,
): unknown {
    switch (config.responseType) {
        case 'arraybuffer':
            return bytes.slice().buffer;
        case 'blob':
            return new Blob([bytes.slice()], { type: contentType });
        default:
            // Text: axios' transformResponse parses the JSON.
            return new TextDecoder().decode(bytes);
    }
}

function toBase64(bytes: Uint8Array): string {
    let s = '';
    for (let i = 0; i < bytes.length; i += 0x8000) {
        s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
    }
    return btoa(s);
}

function fromBase64(text: string): Uint8Array {
    const s = atob(text);
    const bytes = new Uint8Array(s.length);
    for (let i = 0; i < s.length; i++) bytes[i] = s.charCodeAt(i);
    return bytes;
}
