---
name: i18n
description: Translations of the BusyPeople desktop app. Covers the shell's useI18N (frontend/src/i18n.ts) and its gettext functions (__, __n, __p), %s placeholders, extracting with make update-locales, translating frontend/locales/fr_FR/default.po, compiling with make generate, how the shell's catalogs join web's, and where to change a workspace page's text (web). Use when adding or changing any user-facing text in frontend/, when frontend/locales changes, when adding a locale, or when asked to update translations.
---

# i18n

The desktop translates with web's gettext tooling (`@busypeople/lib`, `@busypeople/locales`), on its own catalogs.

## Which texts live here

- **The shell's texts** (`frontend/src`: adding a workspace, signing in, the list): translated here, in `frontend/locales/`.
- **A workspace's pages** (`@busypeople/app`, `@busypeople/ui`): translated in web (`packages/locales`). Change their texts there, never here.

## Writing translatable strings

- In a component: `const { __, __n, __p } = useI18N();`, with `useI18N` imported as `import useI18N from '@desktop/i18n';` (the extractor only reads files that import a `use…` from an i18n module). Outside a component, use `i18n` from the same module.
- **String literals only**: the extractor reads the source, so a variable never reaches the catalog.
- Interpolate with `sprintf` placeholders as trailing arguments: `__('Signed in as %s', email)`. Never concatenate translated fragments.
- `__p(context, text)` when a short text could mean something else (`__p('workspace-list', 'Remove')`); `__n(singular, plural, n, n)` for plurals.
- The product name is **BusyPeople**, in every language.

The shell follows the system's language when BusyPeople has it, else English. Its catalogs are added to web's: the same text takes the desktop's translation.

## Updating the catalogs

1. Extract: `make update-locales` (needs gettext: `brew install gettext`). It writes `frontend/locales/default.pot` and merges it into every `default.po`. Nothing is left fuzzy: a changed entry is emptied, to be translated for real. `en_US` is the language of the source texts: its catalog stays empty.
2. Translate every new or emptied `msgstr ""` of `frontend/locales/fr_FR/default.po` in the same change: no text ships untranslated. Edit only the `msgstr` lines. For French: the typographic apostrophe `’`, a space before `: ; ! ?`, the terms web's catalog already uses (espace de travail, connexion…). Check with `msgfmt -c -o /dev/null frontend/locales/fr_FR/default.po`.
3. Compile: `make generate` (or `pnpm generate` in `frontend/`) writes `frontend/src/generated/locales/<ll_CC>.ts`, gitignored.

## Never

- Edit or commit `frontend/src/generated/`.
- Add a `msgid` by hand: run the extraction.

## New locale

A locale must exist in web first (`@busypeople/locales`), for the pages. Then `pnpm create-locale <ll_CC>` in `frontend/` adds its catalog here, and `make generate` compiles it.
