/**
 * The licenses of everything the app ships: its npm packages (web's
 * `@busypeople/githooks/licenses`), its Go modules (`cmd/licences`) and what
 * the installers add.
 *
 * - `save` writes them for the system built (`GOOS`, else this one), in
 *   `src/generated`, gitignored: `licences.json`, which the Licenses page
 *   shows, and `THIRD_PARTY_LICENSES.txt`, which Vite puts in the built page
 *   for the Help menu and the installers;
 * - `check` fails, for any system, on a license BusyPeople may not ship, on
 *   an entry without its text and on a duplicate.
 */
import {
    type ILicence,
    type IPackageLicense,
    isAllowed,
    licenceList,
} from '@busypeople/githooks/licenses';

import { execFile } from 'node:child_process';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { promisify } from 'node:util';

const run = promisify(execFile);

const root = resolve(import.meta.dirname, '..');
const outDir = join(root, 'src', 'generated');
const systems = ['darwin', 'linux', 'windows'];

/**
 * Texts to add to those a package ships, in `license-texts/`: the license it
 * lacks, or those of code copied in its sources. For one version: read its
 * sources again before moving an entry to a new one.
 */
const ADDED_TEXTS: Readonly<Record<string, string[]>> = {
    // Its repository's license, and the copied code's.
    '@wailsio/runtime@3.1.0': ['wails.txt', 'wails-runtime-notices.txt'],
    // It also embeds a build of its JavaScript runtime.
    'github.com/wailsapp/wails/v3@3.1.0': [
        'wails-go-notices.txt',
        'wails-runtime-notices.txt',
    ],
    'github.com/zalando/go-keyring@0.2.9': ['go-keyring-notices.txt'],
};

/** What the installers add to the app, by system. */
const INSTALLERS: Readonly<Record<string, ILicence[]>> = {
    linux: [
        {
            // Its libfuse is under the LGPL: allowed here only.
            licence:
                'MIT AND BSD-2-Clause AND BSD-3-Clause AND LGPL-2.1-only AND Zlib',
            modification: '',
            name: 'AppImage runtime (AppImage only)',
            source: 'https://github.com/AppImage/type2-runtime',
            text: readText('appimage-runtime.txt'),
            version: '',
        },
    ],
    windows: [
        {
            // Of its compression modules, the installer uses zlib's.
            licence: 'Zlib',
            modification: '',
            name: 'NSIS (installer and uninstaller)',
            source: 'https://nsis.sourceforge.io',
            text: readText('nsis.txt'),
            version: '',
        },
    ],
};

function readText(file: string): string {
    return readFileSync(
        join(import.meta.dirname, 'license-texts', file),
        'utf-8',
    ).trimEnd();
}

/** The app's npm packages, but BusyPeople's own. */
async function npmPackages(): Promise<IPackageLicense[]> {
    const { stdout } = await run(
        'pnpm',
        ['licenses', 'list', '--prod', '--json'],
        { cwd: root, maxBuffer: 64 * 1024 * 1024 },
    );
    return Object.values(
        JSON.parse(stdout) as Record<string, IPackageLicense[]>,
    )
        .flat()
        .filter(({ name }) => !name.startsWith('@busypeople/'));
}

/** The Go modules compiled into the app, by system. */
async function goModules(names: string[]): Promise<Record<string, ILicence[]>> {
    // The command runs here, whatever the system built.
    const env = { ...process.env };
    for (const name of ['CGO_ENABLED', 'GOARCH', 'GOFLAGS', 'GOOS']) {
        delete env[name];
    }
    const { stdout } = await run('go', ['run', './cmd/licences', ...names], {
        cwd: resolve(root, '..'),
        env,
        maxBuffer: 64 * 1024 * 1024,
    });
    return JSON.parse(stdout) as Record<string, ILicence[]>;
}

const key = ({ name, version }: ILicence) => `${name}@${version}`;

/** Everything the app ships on each system, sorted by name. */
async function list(names: string[]): Promise<Record<string, ILicence[]>> {
    const [packages, go] = await Promise.all([npmPackages(), goModules(names)]);
    const npm = licenceList(packages);
    return Object.fromEntries(
        names.map((system) => [
            system,
            [...npm, ...go[system], ...(INSTALLERS[system] ?? [])]
                .map((entry) => ({
                    ...entry,
                    text: [
                        entry.text,
                        ...(ADDED_TEXTS[key(entry)] ?? []).map(readText),
                    ]
                        .filter((text) => text !== '')
                        .join('\n\n'),
                }))
                .sort((a, b) => key(a).localeCompare(key(b), 'en')),
        ]),
    );
}

async function check(): Promise<void> {
    process.stdout.write('>> Checking third-party licenses\n');
    const lists = await list(systems);
    const problems = new Set<string>();
    const seen = new Set<string>();
    const installers = new Set(Object.values(INSTALLERS).flat().map(key));
    for (const system of systems) {
        const names = new Set<string>();
        for (const entry of lists[system]) {
            const id = key(entry);
            if (!installers.has(id) && !isAllowed(entry.licence)) {
                problems.add(
                    `${id}: license ${entry.licence || 'unknown'}, not allowed: read its license file, and allow it in web's @busypeople/githooks only if it is`,
                );
            }
            if (entry.text.trim() === '') {
                problems.add(
                    `${id}: no license text: add it, from its repository, to ADDED_TEXTS (frontend/scripts/licenses.ts)`,
                );
            }
            if (names.has(id)) problems.add(`${id}: listed twice`);
            names.add(id);
            seen.add(id);
        }
    }
    for (const id of Object.keys(ADDED_TEXTS)) {
        if (!seen.has(id)) {
            problems.add(
                `${id}: not shipped any more: read the new version's sources, then update ADDED_TEXTS (frontend/scripts/licenses.ts)`,
            );
        }
    }
    if (problems.size > 0) {
        process.stderr.write(`${[...problems].join('\n')}\n`);
        process.exit(1);
    }
}

/** The list as a text, for who has the app but no workspace open. */
function notice(licences: ILicence[]): string {
    const rule = '='.repeat(64);
    return [
        'BusyPeople contains the following third-party software. Each keeps its own license.\n',
        ...licences.map((entry) =>
            [
                rule,
                `${entry.name} ${entry.version}`.trimEnd(),
                `License: ${entry.licence}`,
                ...(entry.source ? [`Source: ${entry.source}`] : []),
                ...(entry.modification ? [entry.modification] : []),
                '',
                entry.text,
                '',
            ].join('\n'),
        ),
    ].join('\n');
}

async function save(): Promise<void> {
    const system =
        // eslint-disable-next-line turbo/no-undeclared-env-vars -- no Turbo here
        process.env.GOOS ||
        (process.platform === 'win32' ? 'windows' : process.platform);
    const licences = (await list([system]))[system];
    mkdirSync(outDir, { recursive: true });
    writeFileSync(join(outDir, 'licences.json'), JSON.stringify(licences));
    writeFileSync(join(outDir, 'THIRD_PARTY_LICENSES.txt'), notice(licences));
    process.stderr.write(`Listed ${licences.length} licenses (${system})\n`);
}

switch (process.argv[2]) {
    case 'check':
        await check();
        break;
    case 'save':
        await save();
        break;
    default:
        process.stderr.write('Usage: licenses check|save\n');
        process.exit(1);
}
