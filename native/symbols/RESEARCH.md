# Prior art: renaming a symbol across a vault, without rewriting YAML by hand

Time-boxed pass (one sitting). I read only the rename/transaction/YAML-edit paths, not whole
projects. Commit hashes below are the revisions actually read.

## What comparable projects do

| Project | What rename rewrites | Transaction / partial failure | Takeaway |
| --- | --- | --- | --- |
| **SilverBullet** ([rename](https://github.com/silverbulletmd/silverbullet/blob/90f93c4ae74d/plugs/index/refactor.ts), [YAML splice](https://github.com/silverbulletmd/silverbullet/blob/90f93c4ae74d/plugs/index/refactor_yaml.ts)) | Page path, wiki/Markdown links, and links inside frontmatter/data blocks. | Plans every relation from one index snapshot, then writes pages one by one. A failed write is recorded in `failures`; already-written pages stay. No rollback or undo. YAML regions are re-parsed after splicing and left unchanged if the parse no longer matches. | Closest match to our problem: **splice the scalar, then prove the YAML still parses**. It is explicitly best-effort, which is the part we must improve. |
| **Tolaria** ([ADR 0075](https://github.com/refactoringhq/tolaria/blob/676a59553ca3/docs/adr/0075-crash-safe-note-rename-transactions.md), [transaction](https://github.com/refactoringhq/tolaria/blob/676a59553ca3/src-tauri/src/vault/rename_transaction.rs)) | Note path and wikilinks. | Hidden `.tolaria-rename-txn/` holds one manifest and one backup per in-flight file rename; the next vault scan recovers. It only covers the path move. Backlink rewrites are counted separately and surfaced as `failed_updates` ([rename.rs](https://github.com/refactoringhq/tolaria/blob/676a59553ca3/src-tauri/src/vault/rename.rs)). | Validates **manifest + backup + scan-time recovery**. But even Tolaria does not roll back backlink edits; it warns. Our brief asks for the stronger all-or-nothing content transaction. |
| **Dendron** ([engine](https://github.com/dendronhq/dendron/blob/4420715a4217/packages/engine-server/src/DendronEngineV3.ts#L575), [store](https://github.com/dendronhq/dendron/blob/4420715a4217/packages/engine-server/src/drivers/file/storev2.ts)) | Note filename/title, links, tags/titles in other notes. | The engine method is literally marked `// TODO: make atomic`. It bulk-writes referring notes, then deletes the old note and writes the new one. A failed bulk write aborts with an error but leaves earlier writes in place; there is no undo. | The closest workspace-wide precedent, and the clearest evidence that the all-or-nothing journal is not already solved upstream. |
| **Obsidian** ([docs](https://github.com/obsidianmd/obsidian-help/blob/029ba842/en/Linking%20notes%20and%20files/Internal%20links.md)) | Internal links on file rename, controlled by *Files and links → Automatically update internal links*. It does **not** rename frontmatter values. | File-operation level; no vault-wide content transaction. | UX reference: link updates are automatic but can be turned off. Frontmatter-value renames are left to plugins, which is exactly our gap. |
| **Obsidian Vault Schema Refactor** plugin ([executor](https://github.com/MMortise/obsidian-vault-schema-refactor/blob/cf538bc84260/src/transaction/executor.ts)) | Top-level frontmatter **keys** (and Bases references), not values. | Before writing: hash preflight, snapshot manifest, per-file `written` flags. On error it rolls back in reverse, verifies each restored hash, and refuses to clobber a file that changed since the snapshot (`ROLLBACK_INCOMPLETE`). Undo plans also refuse files edited after the transaction. | Independently arrived at almost our journal shape. It stores snapshots beside the manifest; we store the old bytes in the journal. |
| **yaml-language-server** ([rename](https://github.com/redhat-developer/yaml-language-server/blob/bf8ebb5d5065/src/languageservice/services/yamlRename.ts)) | YAML **anchors and aliases** only, using the `yaml` package's CST `SourceToken.offset` and `source.length`; everything else is untouched. | One document; no workspace transaction. | Evidence that LSP rename edits should be byte ranges over the original text, not a reserialized document. Its provider is not a generic scalar-value renamer. |

## Editing YAML without destroying it

**SilverBullet** is the only project found that rewrites scalar values in frontmatter while
keeping the rest of the file. Its pipeline is:

1. Parse the Markdown tree to find frontmatter/data-block regions.
2. Use js-yaml's `listener` positions to find the scalar node around the link.
3. Splice only that range, excluding a trailing `# comment`.
4. Re-quote the whole value only if the spliced raw text no longer parses to the expected
   value.
5. Re-parse the region and **discard the YAML edit** if any value changed.

That last step is the important safety property. Our version makes it stricter: an
unrepresentable value or a failed post-splice parse refuses the plan instead of silently
leaving one note stale, because a half-applied semantic rename is worse than no rename.

**Go YAML wheels considered**

- `gopkg.in/yaml.v3` (already a module dependency): `yaml.Node` has `Line`/`Column` (1-based,
  Unicode code points, as verified with `hé`/`笔记`) and source comments, but **no byte offsets**.
  It keeps duplicate keys in `Node.Content`, so duplicates must be detected by walking the
  mapping. This is enough to locate a scalar; the byte range still needs a small scanner over
  the line to include/exclude quotes, trailing comments, and `\r`.
- `github.com/goccy/go-yaml`: richer AST plus token `Origin`/`Position.Offset`, and reversible
  printing. Rejected because **token offsets are not reliable around comments**. A probe against
  `edee2f91616c` (`lexer.Tokenize`) gave:

  ```text
  "type: Note\n"              actual value byte 6   reported Offset 7
  "# c\ntype: Note\n"         actual 10             reported 10
  "# c\n# d\ntype: Note\n"    actual 14             reported 13
  ```

  That is issue [#856](https://github.com/goccy/go-yaml/issues/856): offsets drift by one per
  preceding comment. The token `Origin` also includes the leading separator (`" Note"`).
  Correcting that is possible, but it means trusting line/column plus our own line map anyway,
  i.e. the same scanner we need for yaml.v3, plus a new dependency and its printer semantics.
  Rejected.
- **Reserialize the document** (as the Obsidian plugin does with the `yaml` package): preserves
  parsed values/comments in that library's style, but rewrites quoting, indentation, key order,
  and line endings. The brief requires byte-for-byte preservation of everything except the
  value, so this is ruled out.

**Decision:** keep `gopkg.in/yaml.v3` for parsing/validation and positions, and add a small
frontmatter scanner that converts `Line`/`Column` to a byte offset and finds the raw scalar
bounds (quoted content vs. plain text vs. trailing comment). Splice the raw content bytes only;
never reserialize. Re-parse the result and require the target value to equal the new name before
the edit enters the plan.

## What we adopt, and what we deliberately do not

Adopted:

- Plan from one index snapshot; carry the whole-file hash plus the expected old bytes.
- Preflight every file before the first write; re-check the hash immediately before each write.
- Snapshot old bytes *before* the write intent, not after.
- A manifest/journal with explicit states, written before each write; recovery prefers
  "all intended writes landed → complete", otherwise restore every file to its old bytes.
- Rollback verifies hashes and refuses to clobber a file that changed underneath it; leave the
  journal in a failed/rolling-back state for a later recovery rather than lying.
- Undo restores recorded bytes and refuses if any file was edited after the rename.
- Progress callback and context cancellation between files; cancellation is a rollback.

Rejected:

- Best-effort partial success (Dendron, SilverBullet, Tolaria backlinks). The product decision
  is transactional writes; a semantic symbol rename that leaves half the vault on the old value
  is not acceptable.
- Whole-document YAML reserialization. It cannot meet the "only the value's bytes" promise.
- Alias-only rename. Explicitly out of scope for this engine.
- Renaming YAML anchors/aliases (yaml-language-server's provider). Different feature; our
  symbols are values, and rewriting an anchor would change unrelated aliases.

## Ruled out: traps this package must not fall into

- **Do not trust `Line`/`Column` as byte positions.** Columns are code points; convert through a
  line-start table and the UTF-8 rune length. CRLF keeps `\r` out of the value and out of the
  range.
- **Do not rewrite a scalar you cannot delimit.** Block scalars, aliases, anchored values,
  multiline quoted values, and non-scalar `type` values are reported, never guessed at.
- **Do not let a comment become part of the value.** A `#` starts a comment only after
  whitespace in a plain scalar; quoted values end at the matching quote, with `''` and `\"`
  escapes handled.
- **Do not accept ambiguous keys.** Duplicate target keys make the edit ambiguous; refuse the
  plan and name the file.
- **Do not validate only the old file.** Parse the post-splice bytes and require the target
  field to decode to exactly the new name; this catches unsafe plain values and bad escaping.
- **Do not write without a durable intent.** The journal must contain the old bytes before the
  first file write, and must be rewritten with state before every subsequent write. A crash
  between the write and the state update is recovered by comparing the file with the expected
  new bytes derived from the journal, not by trusting the last state.
- **Do not roll back by rewriting from the index or a re-render.** Restore the recorded old
  bytes exactly; that is the only way undo can be byte-exact.
- **Do not clobber concurrent edits.** If a file matches neither the recorded old hash nor the
  expected new hash, leave it alone and report; the journal remains non-terminal.

## What a future `Tag`/`Status` kind needs

- `Status` is another top-level scalar: the scan/splice path is identical; only the key changes.
- `Tag` is usually a sequence (`tags: [a, b]` or a block list), so the current "one scalar per
  top-level key" model is not enough. It needs per-item ranges, index-aware edits, and a
  decision for flow vs. block style. That is a separate scanner feature, not a `Kind` constant.
- Both need the registry schema to key by kind (`type`/`status`/`tags`), not just `types`.
