/**
 * The desktop's translations, with web's gettext tooling
 * (`@busypeople/lib`, `@busypeople/locales`):
 *
 * - `update` extracts the texts of `src` into `locales/default.pot`, then
 *   merges it into every `locales/<ll_CC>/default.po` (gettext's `msgmerge`);
 * - `compile` writes the catalogs as `src/generated/locales/<ll_CC>.ts`,
 *   gitignored, which `src/i18n.ts` adds to web's own;
 * - `create <ll_CC>` adds a locale's catalog.
 */
import { compileLocale } from '@busypeople/locales/cmd/compile';
import { getLocales, updateLocales } from '@busypeople/locales/cmd/update';

import { execFileSync } from 'node:child_process';
import { mkdirSync, rmSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join, resolve } from 'node:path';

const root = resolve(import.meta.dirname, '..');
const localesDir = join(root, 'locales');
const outDir = join(root, 'src', 'generated', 'locales');

/** Extracts the texts of src into locales/default.pot. */
function extract(): void {
    const cli = createRequire(import.meta.url).resolve(
        '@busypeople/lib/i18n/extract/cli',
    );
    execFileSync(
        process.execPath,
        [
            '--import',
            'tsx',
            cli,
            '--output',
            localesDir,
            '--root',
            root,
            'src/**/*.{ts,tsx}',
        ],
        { cwd: root, stdio: 'inherit' },
    );
}

/** Writes every locale's catalog into src/generated/locales. */
function compile(): void {
    rmSync(outDir, { force: true, recursive: true });
    mkdirSync(outDir, { recursive: true });
    for (const code of getLocales(localesDir)) {
        const count = compileLocale(code, localesDir, outDir);
        process.stderr.write(`Compiled ${code}: ${count} messages\n`);
    }
}

const [command, code] = process.argv.slice(2);
switch (command) {
    case 'compile':
        compile();
        break;
    case 'create':
        if (!code) {
            process.stderr.write('Usage: locales create <ll_CC>\n');
            process.exit(1);
        }
        // The merge creates the catalogs a locale's directory lacks.
        mkdirSync(join(localesDir, code));
        updateLocales(localesDir);
        break;
    case 'update':
        extract();
        updateLocales(localesDir);
        break;
    default:
        process.stderr.write('Usage: locales update|compile|create <ll_CC>\n');
        process.exit(1);
}
