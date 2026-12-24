/**
 * Fails on a production dependency of the frontend whose license BusyPeople
 * may not ship: the same rules as web's (`@busypeople/githooks/licenses`).
 */
import {
    disallowed,
    type IPackageLicense,
} from '@busypeople/githooks/licenses';

import { execFileSync } from 'node:child_process';
import { resolve } from 'node:path';

const out = execFileSync('pnpm', ['licenses', 'list', '--prod', '--json'], {
    cwd: resolve(import.meta.dirname, '..'),
    encoding: 'utf-8',
    maxBuffer: 64 * 1024 * 1024,
});
const packages = Object.values(
    JSON.parse(out) as Record<string, IPackageLicense[]>,
).flat();
const refused = disallowed(packages);

process.stdout.write('>> Checking third-party licenses\n');
if (refused.length > 0) {
    process.stderr.write(
        `${refused.join('\n')}\n>> Forbidden, restricted or unknown licenses: read the license file, and allow it in web's @busypeople/githooks only if it is.\n`,
    );
    process.exit(1);
}
