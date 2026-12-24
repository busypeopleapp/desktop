import { useEffect } from 'react';

import { Native as native } from '@bindings/native';
import useI18N from '@desktop/i18n';
import { Events } from '@wailsio/runtime';

/** How many notifications' actions are kept: the oldest go first. */
const KEPT = 100;

/** What the page can do from a notification, which Go names by its key. */
interface INotificationActions {
    answer?: () => Promise<void>;
    decline?: () => Promise<void>;
    reply?: (text: string) => Promise<void>;
    /** The notification's own words, to say a reply wasn't sent. */
    subtitle: string;
    title: string;
}

/** What `notification:reply` and `notification:action` carry. */
interface IActed {
    action?: string;
    key?: string;
    path?: string;
    text?: string;
    workspace?: string;
}

const kept = new Map<string, INotificationActions>();

/**
 * Keeps a notification's actions for when the user acts on it, and names
 * them: its key, which Go gives back with the action.
 */
export function keepActions(actions: INotificationActions): string {
    const key = crypto.randomUUID();
    kept.set(key, actions);
    for (const old of kept.keys()) {
        if (kept.size <= KEPT) break;
        kept.delete(old);
    }
    return key;
}

/** Forgets a notification's actions: they can't be done any more. */
export function forgetActions(key: string) {
    kept.delete(key);
}

/**
 * Acts on the notifications' replies and buttons, which Go sends to the
 * page, with the actions kept: a reply sent in its chat (a notification
 * says when it wasn't), a call answered or declined. An action gone (the
 * page reloaded, the call ended) opens the notification's page instead.
 * Mounted once, in the shell.
 */
export function useNotificationActions() {
    const { __ } = useI18N();
    useEffect(() => {
        const show = (acted: IActed) => {
            if (typeof acted.workspace !== 'string') return;
            void native.Show({ path: acted.path, workspace: acted.workspace });
        };
        const offReply = Events.On(
            'notification:reply',
            (event: { data: unknown }) => {
                const acted = (event.data ?? {}) as IActed;
                const actions = acted.key ? kept.get(acted.key) : undefined;
                if (!actions?.reply || typeof acted.text !== 'string') {
                    show(acted);
                    return;
                }
                actions.reply(acted.text).catch((err: unknown) => {
                    void native.Log(
                        'warn',
                        acted.workspace ?? '',
                        `notification's reply not sent: ${String(err)}`,
                    );
                    void native.Notify({
                        body: actions.title,
                        path: acted.path,
                        subtitle: actions.subtitle,
                        title: __('Your reply wasn’t sent'),
                        workspace: acted.workspace ?? '',
                    });
                });
            },
        );
        const offAction = Events.On(
            'notification:action',
            (event: { data: unknown }) => {
                const acted = (event.data ?? {}) as IActed;
                const actions = acted.key ? kept.get(acted.key) : undefined;
                const run =
                    acted.action === 'answer'
                        ? actions?.answer
                        : acted.action === 'decline'
                          ? actions?.decline
                          : undefined;
                if (!run) {
                    show(acted);
                    return;
                }
                if (acted.key) forgetActions(acted.key);
                run().catch(
                    (err: unknown) =>
                        void native.Log(
                            'warn',
                            acted.workspace ?? '',
                            `notification's ${acted.action} failed: ${String(err)}`,
                        ),
                );
            },
        );
        return () => {
            offReply();
            offAction();
        };
    }, [__]);
}
