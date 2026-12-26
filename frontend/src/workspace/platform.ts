import { createMemoryRouter } from 'react-router';

import type { AppRouter, IPlatform } from '@busypeople/app/platform/context';
import { adminOrigin, workspaceOrigin } from '@busypeople/lib/domains/hosts';
import type { ILicence } from '@busypeople/lib/licences/types';

import { Calls as calls } from '@bindings/calls';
import { Native as native } from '@bindings/native';
import type { Workspace } from '@bindings/shell/models';
import { setUnread } from '@desktop/unread';
import {
    forgetPage,
    lastPage,
    rememberPage,
} from '@desktop/workspace/last-page';
import {
    forgetActions,
    keepActions,
} from '@desktop/workspace/notification-actions';
import { Browser } from '@wailsio/runtime';

/** The desktop's platform, which the shell can also send to a page. */
export interface IDesktopPlatform extends IPlatform {
    /**
     * Goes to a page of the workspace (a notification's), now or when the
     * pages' router comes.
     *
     * @param path - The page, from `/`, with its query.
     */
    open: (path: string) => void;
}

/**
 * The licenses of what the app ships, listed by the build
 * (`scripts/licenses.ts`): loaded when the Licenses page asks only.
 */
async function loadLicences(): Promise<ILicence[]> {
    return (await import('@desktop/generated/licences.json')).default;
}

/**
 * The desktop app, for one workspace's pages: the workspace is the one
 * opened in the window, not the page's address (the app's own); its
 * location is kept in memory; other sites open in the system browser.
 */
export function desktopPlatform(
    ws: Workspace,
    options: {
        /**
         * Calls run in the call window, and ring in the main window, which
         * comes forward for them (the main window's pages); absent, they
         * run in the page (the call window's own).
         */
        callWindow?: boolean;
        onLeave: () => void;
        /**
         * Opens at the page the workspace was left at, and remembers it as
         * the user goes (the workspace shown); absent, at `/`.
         */
        resumes?: boolean;
        version: string;
    },
): IDesktopPlatform {
    // The workspace's protocol and port, which its instance's addresses
    // share.
    const { port, protocol } = new URL(ws.url);
    const page = { port, protocol };
    let path = options.resumes ? lastPage(ws.id) : '/';
    const goTo = (p: string) => {
        path = p;
        if (options.resumes) rememberPage(ws.id, p);
    };
    // The router running, once the pages made it.
    let router: AppRouter | undefined;
    // The actions of the call ringing's notification, if any.
    let ringingKey: string | undefined;

    return {
        appDomain: ws.appDomain,
        host: { kind: 'workspace', slug: ws.slug },
        instanceURL: (p = '/') => `${adminOrigin(ws.appDomain, page)}${p}`,
        kind: 'desktop',
        leave: (url) => {
            void Browser.OpenURL(url);
            forgetPage(ws.id);
            options.onLeave();
        },
        licences: loadLicences,
        // The system's notifications, once the user allowed them.
        // A click on one opens its page; a chat's has a reply field.
        notify: ({ body, path: page, reply, title }) =>
            void native.Notify({
                body: body ?? '',
                key: reply
                    ? keepActions({ reply, subtitle: ws.name, title })
                    : '',
                path: page ?? '',
                reply: reply !== undefined,
                subtitle: ws.name,
                title,
                workspace: ws.id,
            }),
        open: (page) => {
            if (router) void router.navigate(page);
            else goTo(page);
        },
        openCall: options.callWindow
            ? (call) => void calls.Open(ws.id, JSON.stringify(call))
            : undefined,
        openExternal: (url) => void Browser.OpenURL(url),
        pageURL: (p) => `${workspaceOrigin(ws.slug, ws.appDomain, page)}${p}`,
        reload: () => window.location.reload(),
        // A call ringing in the main window: it comes forward if hidden
        // or minimized, and, when it isn't in front, a notification says
        // it, with Answer (when it can be answered now) and Decline, until
        // it rings no more.
        ringing: options.callWindow
            ? (call) => {
                  if (ringingKey) forgetActions(ringingKey);
                  ringingKey = undefined;
                  if (!call) {
                      void native.StopRinging(ws.id);
                      return;
                  }
                  void calls.Ring(ws.id, call.chat, call.id);
                  ringingKey = keepActions({
                      answer: call.answer,
                      decline: call.decline,
                      subtitle: ws.name,
                      title: call.title,
                  });
                  if (document.hasFocus()) return;
                  void native.Ring({
                      answerable: call.answer !== undefined,
                      body: call.body,
                      call: call.id,
                      key: ringingKey,
                      path: `/chats/${call.chat}`,
                      subtitle: ws.name,
                      title: call.title,
                      workspace: ws.id,
                  });
              }
            : undefined,
        routing: {
            createRouter: (routes) => {
                const made = createMemoryRouter(routes, {
                    initialEntries: [path],
                });
                made.subscribe(({ location }) => {
                    goTo(
                        `${location.pathname}${location.search}${location.hash}`,
                    );
                });
                router = made;
                return made;
            },
            pathname: () => new URL(path, 'http://localhost').pathname,
            replacePath: goTo,
        },
        // The rail shows it, and the app's icon the workspaces' total.
        setBadge: (count) => setUnread(ws.id, count),
        // The main window shows every workspace (the others alive behind
        // the one shown): a call ringing names its own.
        severalWorkspaces: options.callWindow ?? false,
        version: options.version,
        workspaceURL: (slug, p = '/') =>
            `${workspaceOrigin(slug, ws.appDomain, page)}${p}`,
    };
}
