// rename-driver drives gopls (or prints gorename commands) for batch
// identifier renames.
//
// Modes:
//
//	rename-driver -root DIR -file F.go -line 8 -col 1 -new NAME      one rename
//	rename-driver -root DIR -list renames.tsv                        batch
//	  list lines:  <file>:<line>:<col>:<newname>   (line 1-based,
//	               col 1-based UTF-16 code units, as gopls/LSP counts)
//
// Output modes (both modes):
//
//	default   print a per-file edit summary, change nothing
//	-apply    apply the workspace edits to disk
//	-diff     print the edits per file, change nothing
//	-version  print "rename-driver/3" and exit (used by wrapper scripts to
//	          detect a stale bin/ binary)
//
// Batch lists may contain several renames for the same file. They are
// grouped per file, applied from the end of the file towards the start, and
// the gopls overlay is refreshed with the real file contents after every
// rename. Pending target offsets are shifted by each applied edit, so a
// length change cannot make the next rename hit the wrong identifier.
//
// -rollback-on-error snapshots every modified file and restores all of them
// if any rename in the batch fails. Without the flag the driver commits
// rename by rename, like earlier versions did; a failure leaves the
// successful renames on disk and exits 1.
//
// gopls is started as `gopls serve` on stdio. The tree must type-check.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const driverVersion = "rename-driver/3"

func now() time.Time { return time.Now() }

type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}
type TextEdit struct {
	Range   Range  `json:"range"`
	NewText string `json:"newText"`
}
type TextDocumentItem struct {
	URI  string `json:"uri"`
	Lang string `json:"languageId"`
	Ver  int    `json:"version"`
	Text string `json:"text"`
}
type TextDocumentIdentifier struct {
	URI string `json:"uri"`
}
type VersionedTextDocumentIdentifier struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
}
type DidOpenParams struct {
	TextDocument TextDocumentItem `json:"textDocument"`
}
type DidChangeParams struct {
	TextDocument   VersionedTextDocumentIdentifier `json:"textDocument"`
	ContentChanges []struct {
		Text string `json:"text"`
	} `json:"contentChanges"`
}
type RenameParams struct {
	TextDocument TextDocumentIdentifier `json:"textDocument"`
	Position     Position               `json:"position"`
	NewName      string                 `json:"newName"`
}
type DocumentChanges struct {
	TextDocument VersionedTextDocumentIdentifier `json:"textDocument"`
	Edits        []TextEdit                      `json:"edits"`
}
type WorkspaceEdit struct {
	Changes         map[string][]TextEdit `json:"changes,omitempty"`
	DocumentChanges []DocumentChanges     `json:"documentChanges,omitempty"`
}

var nextID = 1

type rpcConn struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	stderr io.Writer
}

func toURI(p string) string {
	p, _ = filepath.Abs(p)
	return "file://" + p
}
func fromURI(u string) string { return strings.TrimPrefix(u, "file://") }

func (c *rpcConn) call(method string, params any) (json.RawMessage, error) {
	id := nextID
	nextID++
	req := map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
	b, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(b), b); err != nil {
		return nil, err
	}
	for {
		// read header block
		size := -1
		for {
			line, err := c.out.ReadString('\n')
			if err != nil {
				return nil, fmt.Errorf("read header: %w", err)
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			if strings.HasPrefix(strings.ToLower(line), "content-length:") {
				size, _ = strconv.Atoi(strings.TrimSpace(strings.SplitN(line, ":", 2)[1]))
			}
		}
		if size < 0 {
			return nil, fmt.Errorf("no Content-Length header")
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(c.out, body); err != nil {
			return nil, err
		}
		var msg struct {
			ID     any             `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(body, &msg); err != nil {
			return nil, err
		}
		if msg.Method != "" { // server->client notification/request: ignore
			if msg.ID != nil { // server request needing response
				resp := map[string]any{"jsonrpc": "2.0", "id": msg.ID, "result": nil}
				rb, _ := json.Marshal(resp)
				fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(rb), rb)
			}
			continue
		}
		if msg.Error != nil {
			return nil, fmt.Errorf("server error: %s", msg.Error.Message)
		}
		return msg.Result, nil
	}
}

func (c *rpcConn) notify(method string, params any) error {
	req := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.in, "Content-Length: %d\r\n\r\n%s", len(b), b)
	return err
}

// lineStart returns the byte offset of the start of 0-based line n.
func lineStart(data []byte, n int) (int, error) {
	off := 0
	for line := 0; line < n; line++ {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 {
			return 0, fmt.Errorf("line %d out of range (file has %d lines)", n+1, line+1)
		}
		off += i + 1
	}
	return off, nil
}

// positionToOffset converts an LSP position (0-based line, UTF-16 code unit
// column) to a byte offset. gopls counts columns in UTF-16 units, not runes.
func positionToOffset(data []byte, p Position) (int, error) {
	start, err := lineStart(data, p.Line)
	if err != nil {
		return 0, err
	}
	end := len(data)
	if i := bytes.IndexByte(data[start:], '\n'); i >= 0 {
		end = start + i
	}
	units, i := 0, start
	for i < end {
		if units == p.Character {
			return i, nil
		}
		if units > p.Character {
			break
		}
		r, size := utf8.DecodeRune(data[i:end])
		if r == utf8.RuneError && size == 1 {
			units++
		} else if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
		i += size
	}
	if units == p.Character {
		return i, nil
	}
	return 0, fmt.Errorf("column %d out of range on line %d", p.Character+1, p.Line+1)
}

// offsetToPosition is the inverse of positionToOffset.
func offsetToPosition(data []byte, off int) Position {
	if off < 0 {
		off = 0
	}
	if off > len(data) {
		off = len(data)
	}
	line := bytes.Count(data[:off], []byte{'\n'})
	lineStart := bytes.LastIndexByte(data[:off], '\n') + 1
	units, i := 0, lineStart
	for i < off {
		r, size := utf8.DecodeRune(data[i:off])
		if r == utf8.RuneError && size == 1 {
			units++
		} else if r > 0xFFFF {
			units += 2
		} else {
			units++
		}
		i += size
	}
	return Position{Line: line, Character: units}
}

type target struct {
	doc     *doc
	offset  int // current byte offset of the identifier
	newName string
	file    string // as written in the list, for messages
	line    int
	col     int
}

type doc struct {
	path     string
	uri      string
	data     []byte // current contents
	original []byte // contents at load time, for dry runs and rollback
	version  int
	open     bool
	targets  []*target // sorted by offset descending
}

type rpcEdit struct {
	doc   *doc
	edit  TextEdit
	start int
	end   int
}

func newDoc(path string) (*doc, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	return &doc{
		path:     abs,
		uri:      toURI(abs),
		data:     data,
		original: append([]byte(nil), data...),
	}, nil
}

func (c *rpcConn) syncDoc(d *doc) error {
	if !d.open {
		if err := c.notify("textDocument/didOpen", DidOpenParams{TextDocument: TextDocumentItem{
			URI: d.uri, Lang: "go", Ver: 1, Text: string(d.data),
		}}); err != nil {
			return err
		}
		d.version = 1
		d.open = true
		return nil
	}
	d.version++
	return c.notify("textDocument/didChange", DidChangeParams{
		TextDocument: VersionedTextDocumentIdentifier{URI: d.uri, Version: d.version},
		ContentChanges: []struct {
			Text string `json:"text"`
		}{{Text: string(d.data)}},
	})
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0644)
}

func main() {
	root := flag.String("root", ".", "module/workspace root")
	gopls := flag.String("gopls", "gopls", "path to gopls")
	file := flag.String("file", "", "target file for single rename")
	line := flag.Int("line", 0, "1-based line of identifier")
	col := flag.Int("col", 0, "1-based UTF-16 column of identifier start")
	newName := flag.String("new", "", "new identifier name")
	list := flag.String("list", "", "file with lines file:line:col:newname")
	apply := flag.Bool("apply", false, "write edits to disk")
	diffMode := flag.Bool("diff", false, "print edit list instead of summary")
	verbose := flag.Bool("v", false, "verbose timing")
	rollback := flag.Bool("rollback-on-error", false, "restore every modified file if a rename fails")
	showVersion := flag.Bool("version", false, "print the driver version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(driverVersion)
		return
	}
	if *apply && *diffMode {
		fmt.Fprintln(os.Stderr, "-apply and -diff are mutually exclusive")
		os.Exit(2)
	}

	type task struct {
		file string
		line int
		col  int
		newN string
	}
	var tasks []task
	if *list != "" {
		f, err := os.Open(*list)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		lineNo := 0
		for sc.Scan() {
			lineNo++
			s := strings.TrimSpace(sc.Text())
			if s == "" || strings.HasPrefix(s, "#") {
				continue
			}
			parts := strings.Split(s, ":")
			if len(parts) != 4 {
				fmt.Fprintf(os.Stderr, "%s:%d: want file:line:col:newname, got %q\n", *list, lineNo, s)
				os.Exit(2)
			}
			l, err1 := strconv.Atoi(strings.TrimSpace(parts[1]))
			c, err2 := strconv.Atoi(strings.TrimSpace(parts[2]))
			n := strings.TrimSpace(parts[3])
			if err1 != nil || err2 != nil || l <= 0 || c <= 0 || n == "" {
				fmt.Fprintf(os.Stderr, "%s:%d: bad line/column/name in %q\n", *list, lineNo, s)
				os.Exit(2)
			}
			tasks = append(tasks, task{strings.TrimSpace(parts[0]), l, c, n})
		}
		if err := sc.Err(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	} else {
		if *file == "" || *line == 0 || *col == 0 || *newName == "" {
			fmt.Fprintln(os.Stderr, "need -file -line -col -new or -list")
			os.Exit(2)
		}
		tasks = append(tasks, task{*file, *line, *col, *newName})
	}
	if len(tasks) == 0 {
		fmt.Fprintln(os.Stderr, "no rename tasks")
		os.Exit(2)
	}

	// Group targets per file before talking to gopls. Sorting each group by
	// descending offset means an edit cannot move a target that is still
	// pending; any edit that does reach one is detected and reported.
	docs := map[string]*doc{}
	var docOrder []string
	seenTarget := map[string]map[int]bool{}
	for _, t := range tasks {
		abs, err := filepath.Abs(t.file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		d := docs[abs]
		if d == nil {
			d, err = newDoc(abs)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%s: %v\n", t.file, err)
				os.Exit(1)
			}
			docs[abs] = d
			docOrder = append(docOrder, abs)
		}
		off, err := positionToOffset(d.original, Position{Line: t.line - 1, Character: t.col - 1})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s:%d:%d: %v\n", t.file, t.line, t.col, err)
			os.Exit(1)
		}
		if seenTarget[abs] == nil {
			seenTarget[abs] = map[int]bool{}
		}
		if seenTarget[abs][off] {
			fmt.Fprintf(os.Stderr, "%s:%d:%d: duplicate target offset %d in batch list\n", t.file, t.line, t.col, off)
			os.Exit(2)
		}
		seenTarget[abs][off] = true
		d.targets = append(d.targets, &target{
			doc: d, offset: off, newName: t.newN, file: t.file, line: t.line, col: t.col,
		})
	}
	for _, d := range docs {
		sort.Slice(d.targets, func(i, j int) bool { return d.targets[i].offset > d.targets[j].offset })
	}
	sort.Strings(docOrder)

	cmd := exec.Command(*gopls, "serve")
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	c := &rpcConn{cmd: cmd, in: in, out: bufio.NewReader(out), stderr: stderr}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "start gopls:", err)
		os.Exit(1)
	}
	closed := false
	closeDocs := func() {
		if closed {
			return
		}
		closed = true
		for _, d := range docs {
			if d.open {
				c.notify("textDocument/didClose", struct {
					TextDocument TextDocumentIdentifier `json:"textDocument"`
				}{TextDocumentIdentifier{URI: d.uri}})
			}
		}
	}
	defer func() {
		closeDocs()
		c.notify("shutdown", nil)
		c.notify("exit", nil)
		cmd.Wait()
	}()

	initParams := map[string]any{
		"processId": os.Getpid(),
		"rootUri":   toURI(*root),
		"capabilities": map[string]any{
			"textDocument": map[string]any{
				"rename": map[string]any{
					"dynamicRegistration": false,
					"prepareSupport":      true,
				},
			},
		},
		"workspace": map[string]any{"workspaceFolders": []map[string]any{
			{"uri": toURI(*root), "name": "root"},
		}},
	}
	if _, err := c.call("initialize", initParams); err != nil {
		fmt.Fprintln(os.Stderr, "initialize:", err)
		fmt.Fprintln(os.Stderr, stderr.String())
		os.Exit(1)
	}
	c.notify("initialized", map[string]any{})

	originals := map[string][]byte{} // first content seen, for rollback
	written := map[string]bool{}
	rollbackAll := func() {
		paths := make([]string, 0, len(written))
		for p := range written {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			if data, ok := originals[p]; ok {
				if err := writeFile(p, data); err != nil {
					fmt.Fprintf(os.Stderr, "rollback %s: %v\n", p, err)
				}
			}
		}
		if len(paths) > 0 {
			fmt.Fprintf(os.Stderr, "rolled back %d file(s)\n", len(paths))
		}
	}

	// getDoc returns the shared state for a file, loading it from disk on
	// first use (workspace edits can touch files that are not in the list).
	getDoc := func(path string) (*doc, error) {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		if d := docs[abs]; d != nil {
			return d, nil
		}
		d, err := newDoc(abs)
		if err != nil {
			return nil, err
		}
		docs[abs] = d
		return d, nil
	}

	failed := 0
	done := 0
	aborted := false
	fail := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
		failed++
		if *rollback {
			rollbackAll()
			aborted = true
		}
	}

	for _, path := range docOrder {
		d := docs[path]
		for len(d.targets) > 0 && !aborted {
			t := d.targets[0]
			d.targets = d.targets[1:]
			start := now()

			if err := c.syncDoc(d); err != nil {
				fail("%s:%d:%d: sync %s: %v", t.file, t.line, t.col, t.file, err)
				continue
			}
			pos := offsetToPosition(d.data, t.offset)
			res, err := c.call("textDocument/rename", RenameParams{
				TextDocument: TextDocumentIdentifier{URI: d.uri},
				Position:     pos,
				NewName:      t.newName,
			})
			if err != nil {
				fail("%s:%d:%d: rename %q: %v", t.file, t.line, t.col, t.newName, err)
				continue
			}
			var we WorkspaceEdit
			if len(res) > 0 {
				if err := json.Unmarshal(res, &we); err != nil {
					fail("%s:%d:%d: unmarshal edits: %v", t.file, t.line, t.col, err)
					continue
				}
			}

			byURI := map[string][]TextEdit{}
			for u, eds := range we.Changes {
				byURI[u] = append(byURI[u], eds...)
			}
			for _, dc := range we.DocumentChanges {
				byURI[dc.TextDocument.URI] = append(byURI[dc.TextDocument.URI], dc.Edits...)
			}
			uris := make([]string, 0, len(byURI))
			for u := range byURI {
				uris = append(uris, u)
			}
			sort.Strings(uris)

			var edits []rpcEdit
			var editedDocs []*doc
			seenDoc := map[string]bool{}
			bad := false
			for _, u := range uris {
				ed, err := getDoc(fromURI(u))
				if err != nil {
					fail("%s:%d:%d: %v", t.file, t.line, t.col, err)
					bad = true
					break
				}
				if !seenDoc[ed.path] {
					seenDoc[ed.path] = true
					editedDocs = append(editedDocs, ed)
				}
				for _, e := range byURI[u] {
					s, err := positionToOffset(ed.data, e.Range.Start)
					if err != nil {
						fail("%s: bad edit start: %v", ed.path, err)
						bad = true
						break
					}
					ePos, err := positionToOffset(ed.data, e.Range.End)
					if err != nil {
						fail("%s: bad edit end: %v", ed.path, err)
						bad = true
						break
					}
					if s > ePos {
						fail("%s: inverted edit range [%d:%d)", ed.path, s, ePos)
						bad = true
						break
					}
					edits = append(edits, rpcEdit{doc: ed, edit: e, start: s, end: ePos})
				}
				if bad {
					break
				}
			}
			if bad {
				continue
			}

			// Sort/validate per file from the end of the file backwards.
			sort.Slice(edits, func(i, j int) bool {
				if edits[i].doc.path != edits[j].doc.path {
					return edits[i].doc.path < edits[j].doc.path
				}
				return edits[i].start > edits[j].start
			})
			for i := 1; i < len(edits); i++ {
				if edits[i].doc.path != edits[i-1].doc.path {
					continue
				}
				if edits[i].end > edits[i-1].start {
					fail("%s: overlapping rename edits", edits[i].doc.path)
					bad = true
					break
				}
			}
			if bad {
				continue
			}

			// A rename must not swallow another pending target.
			conflict := false
			for _, e := range edits {
				for _, ot := range docs[e.doc.path].targets {
					if ot.offset >= e.start && ot.offset < e.end {
						fail("%s:%d:%d: this rename would also rewrite pending target %s:%d:%d; remove one of them from the list",
							t.file, t.line, t.col, ot.file, ot.line, ot.col)
						conflict = true
						break
					}
				}
				if conflict {
					break
				}
			}
			if conflict {
				continue
			}

			if *verbose || *diffMode {
				for _, e := range edits {
					lineNo := e.edit.Range.Start.Line + 1
					fmt.Fprintf(os.Stderr, "  edit %s %d:%d-%d:%d %q\n", fromURI(e.doc.uri), lineNo,
						e.edit.Range.Start.Character, e.edit.Range.End.Line+1,
						e.edit.Range.End.Character, e.edit.NewText)
				}
			}
			if *diffMode {
				for _, e := range edits {
					fmt.Printf("-%s:%d: [%d:%d) -> %q\n", e.doc.path, e.edit.Range.Start.Line+1,
						e.start, e.end, e.edit.NewText)
				}
			}

			if *apply {
				// Apply per file; each file gets its own copy so a write
				// failure does not leave half-edited buffers in memory.
				for _, ed := range editedDocs {
					var fileEdits []rpcEdit
					for _, e := range edits {
						if e.doc == ed {
							fileEdits = append(fileEdits, e)
						}
					}
					if len(fileEdits) == 0 {
						continue
					}
					before := ed.data
					out := append([]byte(nil), before...)
					for _, e := range fileEdits {
						out = append(out[:e.start], append([]byte(e.edit.NewText), out[e.end:]...)...)
						delta := len(e.edit.NewText) - (e.end - e.start)
						for _, ot := range ed.targets {
							if ot.offset >= e.end {
								ot.offset += delta
							}
						}
					}
					if _, ok := originals[ed.path]; !ok {
						originals[ed.path] = append([]byte(nil), ed.original...)
					}
					if err := writeFile(ed.path, out); err != nil {
						fail("%s: write: %v", ed.path, err)
						bad = true
						break
					}
					written[ed.path] = true
					ed.data = out
				}
				if bad {
					continue
				}
				// Make gopls see exactly what is on disk before the next
				// rename, both for this file and for cross-file edits.
				for _, ed := range editedDocs {
					if err := c.syncDoc(ed); err != nil {
						fail("%s: sync after apply: %v", ed.path, err)
						bad = true
						break
					}
				}
				if bad {
					continue
				}
			} else {
				// Dry run / diff: restore the overlay to the on-disk text so
				// every target is planned against the original file.
				for _, ed := range editedDocs {
					ed.data = ed.original
					if err := c.syncDoc(ed); err != nil {
						fail("%s: sync after dry run: %v", ed.path, err)
						bad = true
						break
					}
				}
				if bad {
					continue
				}
			}

			nfiles := len(editedDocs)
			neds := len(edits)
			el := now().Sub(start)
			done++
			if *verbose {
				fmt.Fprintf(os.Stderr, "[%d/%d] %s:%d:%d -> %s: %d files, %d edits, %dms\n",
					done, len(tasks), t.file, t.line, t.col, t.newName,
					nfiles, neds, el.Milliseconds())
			} else {
				fmt.Printf("%s:%d:%d -> %s: %d files, %d edits\n", t.file, t.line, t.col, t.newName, nfiles, neds)
			}
		}
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "FAILED tasks: %d\n", failed)
		os.Exit(1)
	}
}
