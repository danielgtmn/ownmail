---
type: Convention
title: Languages of the web interface
description: Texts are written in English in t()/FormattedMessage calls (react-intl, ids from the build), German is a hand-kept catalog in du form; the language follows the browser unless chosen with the switch.
tags: [ui, text, web, i18n]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T16:00:00Z }
sources:
  - id: web-agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/web/AGENTS.md
    title: web/AGENTS.md, Languages
  - id: i18n
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/web/src/shared/i18n
    title: web/src/shared/i18n
  - id: vite-config
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/web/vite.config.ts
    title: web/vite.config.ts (FormatJS build plugin)
  - id: issue-26
    resource: https://github.com/ownlabs-dev/ownmail/issues/26
    title: "Issue #26: German user interface"
---

# How it is built

The web interface speaks English and German (#26): `react-intl` with
FormatJS, texts written in the code, ids generated at build time, catalogs
as JSON. English is the source language (the texts were English), the
German catalog is kept by hand in the informal form (du) without machine
translation, and the catalogs are bundled (German loads on demand).[^issue-26]

- `t({ defaultMessage, description? }, values)` works in components and
  plain functions: it reads the current language from a module-level intl
  object that `I18nProvider` sets before drawing; changing the language
  draws the whole interface again (the provider is keyed by it).
  `FormattedMessage` (OwnMail's own, same idea) is for texts with elements.
  So nothing that is evaluated at module level may call `t()`.[^i18n]
- `@formatjs/unplugin` gives each call its id: the hash of text and
  description (`[sha512:contenthash:base64:6]`), with `flatten: false` so
  plurals and selects hash as written, the same way `formatjs extract` does
  for `lang/en.json`. A mismatch shows only at runtime (the English text
  where German should be), so `i18n.test.ts` checks a plural through the
  build.[^vite-config]
- Checks: every id of `en.json` has a German text with the same
  placeholders (`i18n.test.ts`); CI's `npm run i18n:check` fails when
  `en.json` is not what the code extracts.[^web-agents]

# Choosing the language

The choice made with the switch is kept in the browser (`ownmail.language`);
without one, the first of `navigator.languages` OwnMail has (German, else
English). Dates and numbers keep following the browser's locale through
`shared/format`. Texts the server sends (errors, health checks, DNS notes,
mails) stay English. The whole web interface is translated: the mailbox area and every page of
the administration. The activity log puts the details the server records
in a fixed shape into words itself (`modules/activity/sentences.ts`);
lists use `formatList` and numbers the chosen language, never a fixed
`'en'`.
Words read only by screen readers after a button label are messages of
their own, and sentences are never assembled from phrases of other
messages, as German needs the whole sentence to agree. In the
administration the language is chosen in the account menu.[^i18n]

[^web-agents]: web/AGENTS.md, Languages
[^i18n]: web/src/shared/i18n
[^vite-config]: web/vite.config.ts
[^issue-26]: https://github.com/ownlabs-dev/ownmail/issues/26
