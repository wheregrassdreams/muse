# The `[[` completion: one space, one form

The completion panel and the editor must agree on two things the report of
2026-12-06 showed they did not: *where* the token is and *what* a link writes.

## The space

`updateWikiSuggestions` (native/nativeui/workbench/features/editor/
inline_wiki_suggestions_adapter.go) computes the token once, in
`wikiTokenAt`: the range from `lineStart+open+2` to the caret, in the
document's own source bytes. Both the popup's report (`Frame.SourceRange`) and
the accept read that space, so the arithmetic is the same before and after:

```
source:         ... the token:  [[ J o u r ]] ...
byte offsets:                   ^start      ^end (= caret)
accept:          replace(start, end, "2026-11-12"); caret = start + 11
```

The defect was not the arithmetic but its **revision**: the popup's range is a
fact about the document at the revision it was built. The first save writes the
managed frontmatter above the body — a system edit through
`ReplaceSystem`/`ReplaceAll` — and the popup heard nothing, because
`updateWikiSuggestions` only ran on typing and keys. Every offset below the
insertion then moved by the block's length, and the accept wrote into the old
space:

```
body token                 [43,47)     "Jour"
frontmatter inserted        +92 bytes above everything
the live token             [135,139)
the popup still reports     [43,47)    → "aliase" of "aliases: []"
accept writes              "2026-11-12]]" over [43,47)
caret = 43+11 = 54   <  bodyStart 92   → clamp → first body stop
```

The last line is the reported symptom. The clamp (`clampToBody`,
frontmatter_domain.go) exists so no caret enters a region the page does not
paint; a caret that lands in the hidden frontmatter is pushed to the body's
first stop, which the reader sees as "the top of the page". The screenshot's
link survived because the popup was refreshed by a keystroke in that run; the
same class of run without one also fails, and the app-level test shows the
corrupting accept (the link lands inside the YAML).

The fix keeps the report honest instead of trusting it:

* `wikiInsertionRange` re-reads the token from the caret and requires the same
  query. At the same revision it also requires the range to equal the popup's
  report; at another revision it takes the live token, because that is the
  document the reader is in.
* `wikiSuggestionsView` rebuilds the rows when the token no longer holds its
  query, so the panel follows a system edit on the next frame rather than
  sitting beside a stale range.

## The form

The accept used to write the vault-relative path (`[[Journal/2026-11-12]]`
while the create row wrote `[[name]]`). Both now write `vaultlinks.LinkText`:
the file's stem when the vault has one file by that name, the vault-relative
path only when the stem is ambiguous, and an attachment's file name with its
extension. `[[2026-11-12]]` reads as a date; the path stays available and is
what the picker's caption already shows for disambiguation. The rule is folded
once per frame over the catalogue (`vaultlinks.LinkTexts`) and the editor
writes it through `inline.Suggestion.Insert`, so the popup still knows nothing
about the vault.

## Renders

`native/nativeui/workbench/features/editor/inline_wiki_suggestions_shots_test.go`
renders two accepted carets at 2× in the dark appearance, with the note page's
metadata row above the body:

* `docs/images/wikilink-caret/wiki-accept-mid-document.png` — the caret rests
  inside the link, on the link's own line, below the metadata;
* `docs/images/wikilink-caret/wiki-accept-first-body-line.png` — the caret on
  the first body line, so "top of page" and "correct" can be told apart by eye
  (the clamp's destination is the first body line, not the header band).

Run them with `MUSE_SHOT_DIR=<dir> go test
./nativeui/workbench/features/editor/ -run TestWikiAcceptShots`.

## Tests

* `inline_wiki_suggestions_caret_test.go` — the reproduction (mid-document),
  the reported-range assertion, a system edit above the token, `]]` already
  present, no closer, the empty query, after a scroll, the first body line, and
  a note without frontmatter; plus the target form for notes, attachments and
  collisions.
* `vault/links/suggestions_test.go` — `LinkText` prefers the shortest
  unambiguous name.
* `nativeui/wiki_accept_integration_test.go` — the same accept through the real
  app, with the first save's metadata flush racing the open panel.
