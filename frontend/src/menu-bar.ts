import { useEffect } from 'react';

import { Native as native } from '@bindings/native';
import useI18N from '@desktop/i18n';

/**
 * Gives Go the menu bar's texts in the user's language: its menu shows
 * them, English until then. Their %s stays, for Go to fill in.
 */
export function useMenuBarLabels() {
    const { __, __p } = useI18N();
    useEffect(() => {
        void native.SetLabels({
            add: __('Add a workspace…'),
            away: __('Away'),
            betaUpdates: __('Receive beta updates'),
            checkForUpdates: __('Check for updates…'),
            checkingForUpdates: __('Checking for updates…'),
            doNotDisturb: __('Do not disturb'),
            downloaded: __('%s downloaded', '%s'),
            downloading: __('Downloading BusyPeople %s…', '%s'),
            menus: {
                about: __('About BusyPeople'),
                actualSize: __('Actual size'),
                bringAllToFront: __('Bring all to front'),
                closeWindow: __('Close window'),
                copy: __('Copy'),
                cut: __('Cut'),
                delete: __('Delete'),
                devTools: __('Developer console'),
                edit: __('Edit'),
                file: __('File'),
                find: __('Find…'),
                findNext: __('Find next'),
                findPrevious: __('Find previous'),
                fullScreen: __('Full screen'),
                help: __('Help'),
                hide: __('Hide BusyPeople'),
                hideOthers: __('Hide others'),
                licenses: __('Third-party licenses'),
                minimize: __('Minimize'),
                paste: __('Paste'),
                pasteAndMatchStyle: __('Paste and match style'),
                redo: __('Redo'),
                reload: __('Reload'),
                reportProblem: __('Report a problem…'),
                selectAll: __('Select all'),
                services: __('Services'),
                showAll: __('Show all'),
                showLogs: __('Show the logs'),
                undo: __('Undo'),
                view: __('View'),
                website: __('BusyPeople website'),
                window: __('Window'),
                zoom: __('Zoom'),
                zoomIn: __('Zoom in'),
                zoomOut: __('Zoom out'),
            },
            notifications: {
                answer: __p('call-notification', 'Answer'),
                decline: __('Decline'),
                reply: __('Reply'),
                replyPlaceholder: __('Message'),
            },
            online: __('Online'),
            open: __('Open BusyPeople'),
            pause: __('Pause notifications'),
            pausedTomorrow: __('Notifications paused until tomorrow'),
            pausedUntil: __('Notifications paused until %s', '%s'),
            pauseHour: __('For an hour'),
            pauseTomorrow: __('Until tomorrow'),
            quit: __('Quit BusyPeople'),
            restartToUpdate: __('Restart to update to %s', '%s'),
            resume: __('Resume notifications'),
            search: __('Search BusyPeople…'),
            showInDock: __('Show in Dock'),
            signedOut: __('%s (signed out)', '%s'),
            startAtLogin: __('Open at login'),
            status: __('Status: %s', '%s'),
            updateFailed: __('Couldn’t check for updates'),
            upToDate: __('BusyPeople is up to date'),
        });
    }, [__, __p]);
}
