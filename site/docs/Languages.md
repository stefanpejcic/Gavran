# Languages

<!-- description: Gavran is available in English and Serbian. How to fix a translation or add a new language with one JSON file. -->

Gavran is available in {{language-names}}.

{{language-table}}

Each language is one JSON file in [`web/src/locales`](https://github.com/stefanpejcic/Gavran/tree/main/web/src/locales), keyed by message id, with English (`en.json`) as the source:

```json
"sql.run": "Run",
"sql.rows": { "one": "{count} row", "other": "{count} rows" }
```

- Words in braces such as `{count}` are filled in by Gavran. Keep them, and move them wherever the sentence needs them.
- Messages that depend on a number list every plural form your language has: English has `one` and `other`, Serbian adds `few`.
- Every file has to have every key.

## Fix a translation

Edit its file and run the check:

```sh
cd web && npm ci && npm run check:locales
```

## Add a language

1. Copy `en.json` to the new language code, for example `de.json`, and translate it.
2. Add the code to `loaders` in `web/src/lib/locale.svelte.ts` and to `Locales` in `internal/config/config.go`.
3. Add a `language.<code>` entry with the language's own name to every file.

Send the change as a [pull request](https://github.com/stefanpejcic/Gavran/pulls).
