/**
 * Fails when the built page (`dist`) names an address the app must never
 * call: MediaPipe's usage statistics, which web's copy of it is without.
 */
import { readdirSync, readFileSync } from 'node:fs';
import { join, resolve } from 'node:path';

const FORBIDDEN = ['odml.pa.googleapis.com'];

const dist = resolve(import.meta.dirname, '..', 'dist');
const files = readdirSync(dist, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => join(entry.parentPath, entry.name));
const found = files.flatMap((file) => {
    const content = readFileSync(file);
    return FORBIDDEN.filter((address) => content.includes(address)).map(
        (address) => `${file}: ${address}`,
    );
});

if (!files.some((file) => file.endsWith('index.html'))) {
    process.stderr.write(`No page in ${dist}: build it first\n`);
    process.exit(1);
}
if (found.length > 0) {
    process.stderr.write(
        `${found.join('\n')}\n>> The page must not contain these addresses\n`,
    );
    process.exit(1);
}
