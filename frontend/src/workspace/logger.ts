import { Native as native } from '@bindings/native';
import { Logger } from 'tslog';

/** The pages' logger: debug in dev, info in production, as web. */
export const logger = new Logger<unknown>({
    // eslint-disable-next-line turbo/no-undeclared-env-vars -- Vite built-in set from the build mode, not an env var.
    minLevel: import.meta.env.DEV ? 'DEBUG' : 'INFO',
    persistLevel: true,
});

/**
 * A workspace's logger (none: the shell's own): its warnings and errors
 * also go to the app's log file, with the workspace's id, so one that
 * fails while not shown leaves a trace.
 */
export function workspaceLogger(workspace: string): Logger<unknown> {
    const made = logger.getSubLogger();
    made.attachTransport((entry) => {
        const record = entry as Record<string, unknown> & { _meta?: ILogMeta };
        const meta = record._meta;
        const level = meta?.logLevelName?.toLowerCase();
        if (level !== 'warn' && level !== 'error' && level !== 'fatal') {
            return;
        }
        const args = Object.keys(record)
            .filter((key) => /^\d+$/.test(key))
            .map((key) => describe(record[key]));
        const name = meta?.name ? `[${meta.name}] ` : '';
        logToFile(
            level === 'warn' ? 'warn' : 'error',
            workspace,
            `${name}${args.join(' ')}`,
        );
    });
    return made;
}

/** Writes a page's line to the app's log file, at its level. */
export function logToFile(
    level: 'error' | 'info' | 'warn',
    workspace: string,
    message: string,
) {
    void native.Log(level, workspace, message).catch(() => undefined);
}

/** A logged value, as text: an error's name, message and stack. */
export function describe(value: unknown): string {
    if (value instanceof Error) {
        return `${value.name}: ${value.message}${value.stack ? `\n${value.stack}` : ''}`;
    }
    if (typeof value === 'string') return value;
    try {
        return JSON.stringify(value);
    } catch {
        return String(value);
    }
}

interface ILogMeta {
    logLevelName?: string;
    name?: string;
}
