# Conventions

* [Documentation](documentation.md) - User docs live in docs/ and change in the same PR as the behaviour; this bundle changes with the rules it describes.
* [Git and pull requests](git-and-prs.md) - Conventional Commits, merge commits into protected main, pinned actions, and the public-repository rules.
* [Languages of the web interface](languages.md) - Texts are written in English in t()/FormattedMessage calls (react-intl, ids from the build), German is a hand-kept catalog in du form; the language follows the browser unless chosen with the switch; texts from the server come with codes the web words, and mails follow the language stored per admin and mailbox.
* [Security patterns](security-patterns.md) - Recurring rules for untrusted input, secrets, sessions behind a proxy and answers that leak nothing.
* [Testing and "done means tested"](testing.md) - What has to run before a change counts as done, what CI runs, and the habits for tests.
* [UI text](ui-text.md) - UI text describes the effect for the person, never the technology; light and dark, desktop and 375 px.
