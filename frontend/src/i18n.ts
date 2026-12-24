import Gettext from '@busypeople/lib/i18n/gettext';
import guessLocale from '@busypeople/lib/i18n/guess';
import locales from '@busypeople/locales/list';
import type { IMessage } from '@busypeople/locales/types/locale';

/** The desktop's catalogs (`pnpm locales compile`), by file. */
const catalogs = import.meta.glob<IMessage[]>('./generated/locales/*.ts', {
    eager: true,
    import: 'default',
});

/**
 * Web's locales, each with the desktop's own messages added: they win over
 * web's for the same text.
 */
const available = locales.map((locale) => ({
    ...locale,
    messages: [
        ...locale.messages,
        ...(catalogs[`./generated/locales/${locale.code}.ts`] ?? []),
    ],
}));

/** The system's language, when BusyPeople has it, else English. */
const gettext = new Gettext(guessLocale(available));

/** The shell's gettext functions, outside components too. */
export const i18n = {
    __: gettext._.bind(gettext),
    __n: gettext.GetN.bind(gettext),
    __p: gettext.GetC.bind(gettext),
};

/**
 * The shell's gettext functions, as `useI18N` of `@busypeople/ui` gives them
 * to the pages (see `skills/i18n`): string literals only, `%s` placeholders.
 * The shell follows the system's language, so they never change.
 */
export default function useI18N() {
    return i18n;
}
