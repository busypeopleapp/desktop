import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin, type Rolldown } from 'vite';

type RolldownPlugin = Rolldown.Plugin;

export default defineConfig({
    optimizeDeps: {
        // web's packages ship their React components as .tsx, which Vite only
        // pre-bundles when told: otherwise the CommonJS packages they use
        // (zustand's use-sync-external-store, through @react-three/fiber)
        // fail in the page.
        extensions: ['.tsx'],
        rolldownOptions: {
            plugins: [urlAssets()],
        },
    },
    plugins: [react(), tailwindcss(), licensesFile()],
    resolve: {
        alias: [
            // The Go services' bindings (wails3 generate bindings).
            {
                find: '@bindings',
                replacement: path.resolve(
                    import.meta.dirname,
                    'bindings/github.com/busypeopleapp/desktop/internal',
                ),
            },
            {
                find: '@desktop',
                replacement: path.resolve(import.meta.dirname, 'src'),
            },
        ],
    },
    // Wails' dev proxy dials IPv4 (127.0.0.1), while Vite binds "localhost",
    // which Node resolves to ::1 alone on macOS: the window stays white.
    server: {
        host: '127.0.0.1',
    },
});

/**
 * Puts the third-party licenses' text (`scripts/licenses.ts`) in the built
 * page: the app's Help menu opens it, the installers copy it.
 */
function licensesFile(): Plugin {
    const fileName = 'THIRD_PARTY_LICENSES.txt';
    return {
        apply: 'build',
        generateBundle() {
            this.emitFile({
                fileName,
                source: readFileSync(
                    path.resolve(
                        import.meta.dirname,
                        'src/generated',
                        fileName,
                    ),
                ),
                type: 'asset',
            });
        },
        name: 'desktop:licenses',
    };
}

/**
 * Lets the pre-bundling load the assets web's packages import with `?url`
 * (the call effects' models): in development, their address is the file's
 * own, which the dev server serves. The production build doesn't pre-bundle.
 */
function urlAssets(): RolldownPlugin {
    const prefix = '\0desktop-url:';
    return {
        load(id) {
            if (!id.startsWith(prefix)) return null;
            return `export default ${JSON.stringify(`/@fs${id.slice(prefix.length)}`)};`;
        },
        name: 'desktop:url-assets',
        async resolveId(source, importer) {
            if (!source.endsWith('?url')) return null;
            const file = await this.resolve(
                source.slice(0, -'?url'.length),
                importer,
                {
                    skipSelf: true,
                },
            );
            return file ? `${prefix}${file.id}` : null;
        },
    };
}
