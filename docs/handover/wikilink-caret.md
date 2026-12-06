# Handover: the `[[` completion's caret (branch `lab/wikilink-caret`)

Written 2026-12-06 after the session was interrupted mid-verification. Base is
`c5d6b690`; nothing was pushed.

## 1. State

* Last commits on the branch:
  * `a280cbcb` feat(vault): a completion writes the shortest unambiguous name
  * `9d4fcd85` fix(editor): the link completion writes the range it reports
  * and the docs/handover commits that follow `9d4fcd85`.
* Tree: clean after the docs and handover commits (check `git status`).
* **The cause is found and fixed.** The reported symptom is reachable and was
  reproduced red→green in two layers (editor test, app test).
* The one verification that did **not** finish is the base-vs-branch failing
  set (see §3).

## 2. Findings

### The arithmetic

`updateWikiSuggestions` computes the token from the source:

```
lineStart = lineStartAt(e.Source(), e.Caret())
open      = strings.LastIndex(src[lineStart:caret], "[[")
start     = lineStart + open + 2
end       = e.Caret()
```

Both are **document source byte offsets** — that part is correct and was never
the space mismatch the report suspected. `acceptWikiSuggestion` then did:

```
start, end := frame.SourceRange()   // the popup's last report
replace(start, end, insert)         // insert = target (+ "]]" if none follows)
commit(start+len(target), start+len(target))
```

`commit` does not clamp; it sets the Session selection, `sync()`s, normalizes.
The clamp lives in `setCaret`/`setSelection`/`SetOptions`
(`clampToBody`, frontmatter_domain.go): a caret inside
`[0, frontmatter.BodyStart)` is pushed forward — `clampToBody` to `BodyStart`,
`SetOptions` to `firstStop()`.

### What was actually wrong: the popup's range is per-revision

The popup only refreshed on typing and keys. The first save writes the managed
frontmatter **above the body** through `ReplaceSystem` → `ReplaceAll` (a system
edit the popup never hears). Offsets below it move:

```
body token                 [43,47)      "Jour"
frontmatter inserted       +92 bytes above everything
live token                 [135,139)
popup still reports        [43,47)      → now "aliase" of "aliases: []"
accept writes              "2026-11-12]]" over [43,47)
caret = 43 + 11 = 54   <   bodyStart 92 → clamp → first body stop
```

Measured in the red editor test: source became
`...aliase2026-11-12]]]\ncreated_at: ...` and the caret box was
`{X:115.5 Y:1.8 W:1 H:34.9}` — the body's first line at the very top of the
page, which is exactly the screenshot's shape (the screenshot's bar is a body
line, ~17.5 DIP; the clamp's line depends on which stop it lands on). In the
app-level red test the accepted link landed **inside the YAML**, ~100 bytes
above the token, with the typed `[[Jour]]` still in place.

So: systemic, not a one-off — any edit above the token while the panel is open
moves it. The clamp did not cause the bug; it converted a wrong offset into a
believable "top of the page" instead of an obviously wrong column.

Caveat for the next person: the exact screenshot state (link text correct,
caret at the top) was **not** reproduced pixel for pixel. The reproduced red
states are (a) the link written into the YAML with the caret clamped to the
first body stop, and (b) the caret at the body's first stop. The screenshot is
consistent with the same wrong-range → clamp path, but if a run can be found
where the *inserted text* is correct and only the caret is wrong, that is a
different (paint/layout) path and is **not** covered by these commits.

### The fix (what is in the commits)

* `wikiTokenAt` is the single definition of the token, in source bytes; the
  popup, the accept and the tests read the same function.
* `wikiInsertionRange` re-reads the token from the caret at accept and requires
  the same query. Same revision → it also requires the reported range, so
  "the accepted range equals the range the popup reported" is enforced. Another
  revision → the live token is used (the document moved).
* `wikiSuggestionsView` rebuilds the rows when the token no longer holds its
  query, so a system edit moves the panel on the next frame.
* `Editor.wikiRevision` records the revision the rows were built from.

### Siblings checked

* `]]` already follows (autopair): accept replaces the query, keeps one closer,
  caret before it.
* No closer: the accept writes `]]`, caret before it.
* Empty query (`[[` alone): the picker lists the whole catalogue (it does not
  close — it closes only with no items *and* an empty query), and accepting
  row 0 writes it.
* After a scroll: the range is a document range, so scrolling does not move it;
  the reveal brings the caret back into the viewport.
* Create row: same range rules, and now the same target form.
* No frontmatter: same behaviour (the clamp is conditional on
  `HideFrontmatter` and a non-empty hidden span).

### Target form (decided)

Both accept and create now write `vaultlinks.LinkText`:
**the file's stem when it is unique in the catalogue, the vault-relative path
only when two targets share it; attachments keep their extension.** So
`[[2026-11-12]]` (reads as a date) instead of `[[Journal/2026-11-12]]`, and
`[[B/Notes]]` only when `A/Notes` also exists. `[[path]]` renders as the path
in the page, which is why the stem wins for reading; the picker's caption
already shows the path, which is where disambiguation belongs.

## 3. Not done / open

* **Base-vs-branch failing set was not finished.** The branch run of
  `go test ./nativeui/... ./vault/...` had 61 ok and these failing packages:
  `nativeui` (tabs, shell, link preview, table/callout shots, style fixtures,
  window tests) and `features/editor` (tables, headings, scroll, Vim). They
  look pre-existing (the repo's known failing set in `docs/self-reference.md`
  has the same shape), but the base run was interrupted, so this is **not
  proven**. Re-run both (see §5) and compare the lists.
* The app-level red run should be re-confirmed after the commits, and the
  final `go build ./...` (workspace and `GOWORK=off`) should be run once.
* No verification of the *paint* path if the exact screenshot (correct text,
  wrong caret only) turns out to be reproducible.
* The previous agent's `native/nativeui/probe_blank_save_test.go` was
  **deleted deliberately**: it reproduced nothing (it logged a correct caret
  and slept ~4 s), and the app-level test
  `TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret` covers the same ground
  with an assertion and no sleep beyond the autosave delay.

## 4. Traps

* **`firstStop` vs `clampToBody`.** `setCaret` clamps to the *offset*
  `BodyStart`; `SetOptions` moves the caret to `firstStop()`. A test that only
  asserts `Caret() >= BodyStart()` can pass while the caret is on a hidden
  line, so assert the drawn box against the link's box (see
  `assertCaretInLink`).
* **Stale ranges after any revision change.** The popup has no revision of its
  own; the accept's live re-read is the guard. Do not reintroduce a direct
  `frame.SourceRange()` into `replace` — that was the bug.
* **`h.typ("[[")` is one TextInput event**: the bracket autopair does not fire
  for it, so no `]]` exists and the accept writes the closer. Type `"["`, `"["`
  separately when the test means the autopair path. This bit the first draft
  of `TestWikiAcceptWritesTheRangeThePopupReported`.
* **A text edit that replaces a whole document** (`ReplaceAll(prefix + body)`)
  drops text you did not include: the metadata flush is
  `ReplaceAll(prefix + liveSource)`. Prefer the live source in fixtures.
* **The create row needs an empty result set.** A query whose stem collides
  with an existing note matches that note, so the create row cannot be reached
  with a colliding stem; the collision branch is only safety.
* **The catalogue for `LinkTexts`** is the host's suggestion list. Both
  callbacks must return the *whole* catalogue (the app ignores the query); a
  host that filters by query would hide competitors and shorten an ambiguous
  stem. `wikiCatalogue()` asks with `""` for the create row.
* `wikiSuggestionsView` now calls `updateWikiSuggestions()` inside the build
  pass (when the frame is stale). It calls `layoutIfNeeded`; it did not
  misbehave in the runs that finished, but watch for layout re-entrancy.

## 5. How to verify

```sh
cd native
go test ./nativeui/workbench/features/editor/ -run 'TestWikiAccept|TestWikiSuggestionTargetForm|TestWikiCreate' -count=1 -v
go test ./vault/links/ -run TestLinkText -count=1 -v
go test ./nativeui/ -run TestWikiAcceptSurvivesTheFirstSaveAndLandsTheCaret -count=1 -v
MUSE_SHOT_DIR=/tmp/wiki-caret-shots go test ./nativeui/workbench/features/editor/ -run TestWikiAcceptShots -count=1 -v
go build ./...                 # workspace
GOWORK=off go build ./...      # module mode (needs the local replace)
```

Red proof (temporarily, then revert): in `acceptWikiSuggestion` replace the
`wikiInsertionRange` call with `start, end := frame.SourceRange()` and skip the
`wikiSuggestionsView` rebuild; `TestWikiAcceptAfterSystemEditKeepsTheToken` and
the app-level test fail with the link written into the frontmatter.

### Renders (2×, dark, committed)

* `docs/images/wikilink-caret/wiki-accept-mid-document.png` — accept
  mid-document: the caret is drawn inside `[[2026-11-12]]`, on the link's own
  line, under the metadata row.
* `docs/images/wikilink-caret/wiki-accept-first-body-line.png` — accept on the
  first body line: the caret is inside the link on that line. The clamp's
  destination is the *first body line*, so this scene is where "top of page"
  and "correct" must be distinguishable; here "correct" is the first line
  under the metadata.

Scenes are generated by `TestWikiAcceptShots` (opt-in via `MUSE_SHOT_DIR`):
page = `wikiCaretNote`, `HideFrontmatter`, `TopInset` 16, `HeaderHeight` 30
with a "Note · 1 backlink" row, `tt.SetScale(2)`, `tt.SetDark(true)`.
