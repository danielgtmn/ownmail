---
type: Convention
title: Languages of the web interface
description: Texts are written in English in t()/FormattedMessage calls (react-intl, ids from the build), German is a hand-kept catalog in du form; the language follows the browser unless chosen with the switch; texts from the server come with codes the web words, and mails follow the language stored per admin and mailbox.
tags: [ui, text, web, i18n]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T23:00:00Z }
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
  - id: issue-111
    resource: https://github.com/ownlabs-dev/ownmail/issues/111
    title: "Issue #111: Translate texts the server sends"
  - id: textcode
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/textcode
    title: internal/textcode
  - id: servertexts
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/web/src/shared/servertexts
    title: web/src/shared/servertexts
  - id: lang
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/lang
    title: internal/lang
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
`shared/format`. The whole web interface is translated: the mailbox area and every page of
the administration. The activity log puts the details the server records
in a fixed shape into words itself (`modules/activity/sentences.ts`);
lists use `formatList` and numbers the chosen language, never a fixed
`'en'`.
Words read only by screen readers after a button label are messages of
their own, and sentences are never assembled from phrases of other
messages, as German needs the whole sentence to agree. In the
administration the language is chosen in the account menu.[^i18n]

# Texts from the server

The server words its texts in English and adds a stable code and the named
values (#111): codes from the server, words in the web.[^issue-111]

- An error answer of `/api/` and `/account/api/` is
  `{"error": "…", "code": "…", "params": {…}}`. In `internal/control` an
  error with a code is made with `coded(kind, code, text, name, value, …)`,
  in the mailbox area's API with `writeCoded`; the text has its values as
  `{name}` and `textcode.Fill` puts them in. Internal errors, texts handed
  on from elsewhere and texts only programs see keep no code.[^textcode]
- A Go test per package (`TestServerTexts`) collects every code with its
  English text from the source and writes `web/src/shared/servertexts/*.json`
  (`go test … -update-texts`); a code with two texts fails. The web words
  each code in `servertexts/*.ts` (`defineMessages`), and
  `servertexts.test.ts` checks every code is there with the same values.
  `serverText` falls back to the server's English text for a code it does
  not know, so a newer server never shows an empty message, and programs
  (MCP, scripts) keep reading `error`.[^servertexts]
- Problems with a backup target share the code `backup_target`; the value
  `problem` names which one, worded as `backup_target.<problem>`.
- Notes on DNS records and details of health checks are texts of one or
  more parts: `say(code, text, …)` makes one, `also` adds a part, and the
  answer has `note_words` / `detail_words` beside the English `note` /
  `detail`. The web's `wordsText` words all parts, or keeps the whole
  English text when one part is unknown. A value named `date` is a day
  (`YYYY-MM-DD`) the web writes in the chosen language. The MCP tools keep
  the English texts.

# Languages of mails

Mails have no browser around them, so the language is stored: per admin
(`Language` on the admin row, `PUT /api/session/language`) and per mailbox
in the mail service's own `mail.db` (account preferences,
`PUT /account/api/language`). The web saves it with `useKeepLanguage`:
the interface's language when nothing is saved yet (the first sign-in),
and the one the person picks; a language that only comes from a browser's
settings never replaces one picked on another device. "" (nothing saved)
reads as English.[^lang]

- `internal/lang` (standard library only) has the tags (`en`, `de`),
  `Catalog` (key → language → text with `{values}`, `Check` in each
  package's tests: every language, same values) and sizes and dates for
  each language. Catalogs live next to the code that sends: notices to
  admins (`control/notifytexts.go`), the nearly-full mail
  (`mail/server/quotawarn.go`), invitation notices (`mail/sched`), bounces
  (`mail/queue`) and the default subject of an out-of-office reply
  (`mail/deliver`).
- Bounces of mail a mailbox sent use its language; bounces to senders on
  other servers (forwarded mail) stay English, as no language is known
  for them. Calendar invitations to attendees (iMIP) stay as they are.
- Values that come from elsewhere stay as they are inside a translated
  sentence: a failed backup's stored reason, the mail service's reason for
  blocking a mailbox, SMTP diagnostics.

Still English: a domain's stored check problem and the free-text details
of activity entries.

[^web-agents]: web/AGENTS.md, Languages
[^i18n]: web/src/shared/i18n
[^vite-config]: web/vite.config.ts
[^issue-26]: https://github.com/ownlabs-dev/ownmail/issues/26
[^issue-111]: https://github.com/ownlabs-dev/ownmail/issues/111
[^textcode]: internal/textcode
[^servertexts]: web/src/shared/servertexts
[^lang]: internal/lang
