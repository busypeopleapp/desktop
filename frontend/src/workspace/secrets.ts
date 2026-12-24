import type { ISecretsBackend } from '@busypeople/lib/e2ee/secrets';

import { Store as store } from '@bindings/secrets';

/**
 * Where the pages keep their end-to-end encryption secrets: Go, which seals
 * them on the disk with a key of the system's keychain (web's key vault in
 * a browser, which a page of the app can't reach). Shared by every
 * workspace, as a browser's vault is.
 */
export const desktopSecrets: ISecretsBackend = {
    get: async (key) => {
        const value = await store.Get(key);
        return value === null ? undefined : fromBase64(value);
    },
    put: (key, value) => store.Put(key, toBase64(value)),
    remove: (key) => store.Remove(key),
};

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
