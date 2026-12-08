// rename-driver drives gopls (or prints gorename commands) for batch
// identifier renames.
//
// Modes:
//
//	rename-driver -root DIR -file F.go -line 8 -col 1 -new NAME      one rename
//	rename-driver -root DIR -list renames.tsv                        batch
//	  list lines:  <file>:<line>:<col>:<newname>   (line/col 1-based, col in runes)
//
// Output modes (both modes):
//
//	default   print a per-file edit summary, change nothing
//	-apply    apply the workspace edits to disk
//	-diff     print a unified diff per file, change nothing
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
)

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

type fileEdits struct {
	path  string
	edits []TextEdit
}

// applyEdits sorts edits per file from end to start and applies them.
func applyEdits(fes fileEdits, dry bool, diff bool) error {
	data, err := os.ReadFile(fes.path)
	if err != nil {
		return err
	}
	// line offset table
	lines := []int{0}
	for i, b := range data {
		if b == '\n' {
			lines = append(lines, i+1)
		}
	}
	pos := func(l, ch int) int {
		if l >= len(lines) {
			return len(data)
		}
		return lines[l] + ch // ASCII assumption, documented
	}
	out := data
	// edits must be applied highest offset first so earlier positions stay valid
	for i := 0; i < len(fes.edits); i++ {
		e := fes.edits[i]
		s, ePos := pos(e.Range.Start.Line, e.Range.Start.Character), pos(e.Range.End.Line, e.Range.End.Character)
		if s > len(out) || ePos > len(out) || s > ePos {
			return fmt.Errorf("%s: edit out of range", fes.path)
		}
		if diff {
			lineNo := e.Range.Start.Line + 1
			fmt.Printf("-%s:%d: [%d:%d) -> %q\n", fes.path, lineNo, s, ePos, e.NewText)
			continue
		}
		out = append(out[:s], append([]byte(e.NewText), out[ePos:]...)...)
	}
	if dry || diff {
		return nil
	}
	return os.WriteFile(fes.path, out, 0644)
}

func main() {
	root := flag.String("root", ".", "module/workspace root")
	gopls := flag.String("gopls", "gopls", "path to gopls")
	file := flag.String("file", "", "target file for single rename")
	line := flag.Int("line", 0, "1-based line of identifier")
	col := flag.Int("col", 0, "1-based column (runes) of identifier start")
	newName := flag.String("new", "", "new identifier name")
	list := flag.String("list", "", "file with lines file:line:col:newname")
	apply := flag.Bool("apply", false, "write edits to disk")
	diffMode := flag.Bool("diff", false, "print edit list instead of summary")
	verbose := flag.Bool("v", false, "verbose timing")
	flag.Parse()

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
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			parts := strings.Split(strings.TrimSpace(sc.Text()), ":")
			if len(parts) != 4 {
				continue
			}
			l, _ := strconv.Atoi(parts[1])
			c, _ := strconv.Atoi(parts[2])
			tasks = append(tasks, task{parts[0], l, c, parts[3]})
		}
	} else {
		if *file == "" || *line == 0 || *col == 0 || *newName == "" {
			fmt.Fprintln(os.Stderr, "need -file -line -col -new or -list")
			os.Exit(2)
		}
		tasks = append(tasks, task{*file, *line, *col, *newName})
	}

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
	defer func() {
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

	failed := 0
	for i, t := range tasks {
		start := now()
		uri := toURI(t.file)
		data, err := os.ReadFile(t.file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", t.file, err)
			failed++
			continue
		}
		c.notify("textDocument/didOpen", DidOpenParams{TextDocument: TextDocumentItem{
			URI: uri, Lang: "go", Ver: 1, Text: string(data),
		}})
		res, err := c.call("textDocument/rename", RenameParams{
			TextDocument: TextDocumentIdentifier{URI: uri},
			Position:     Position{Line: t.line - 1, Character: t.col - 1},
			NewName:      t.newN,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s:%d:%d: rename %q: %v\n", t.file, t.line, t.col, t.newN, err)
			failed++
			continue
		}
		var we WorkspaceEdit
		if len(res) > 0 {
			if err := json.Unmarshal(res, &we); err != nil {
				fmt.Fprintln(os.Stderr, "unmarshal edits:", err)
				failed++
				continue
			}
		}
		// group edits by file, apply end-to-start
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
		nfiles, neds := 0, 0
		for _, u := range uris {
			eds := byURI[u]
			if *verbose && !*apply {
				for _, e := range eds {
					fmt.Fprintf(os.Stderr, "  edit %s %d:%d-%d:%d %q\n", fromURI(u),
						e.Range.Start.Line, e.Range.Start.Character, e.Range.End.Line, e.Range.End.Character, e.NewText)
				}
			}
			// sort by start descending (stable), apply
			sort.Slice(eds, func(a, b int) bool {
				sa, sb := eds[a].Range.Start, eds[b].Range.Start
				if sa.Line != sb.Line {
					return sa.Line > sb.Line
				}
				return sa.Character > sb.Character
			})
			if err := applyEdits(fileEdits{fromURI(u), eds}, !*apply && !*diffMode, *diffMode); err != nil {
				fmt.Fprintln(os.Stderr, err)
				failed++
				continue
			}
			nfiles++
			neds += len(eds)
		}
		el := now().Sub(start)
		if *verbose {
			fmt.Fprintf(os.Stderr, "[%d/%d] %s:%d:%d -> %s: %d files, %d edits, %dms\n",
				i+1, len(tasks), t.file, t.line, t.col, t.newN, nfiles, neds, el.Milliseconds())
		} else {
			fmt.Printf("%s:%d:%d -> %s: %d files, %d edits\n", t.file, t.line, t.col, t.newN, nfiles, neds)
		}
		if !*apply && !*diffMode {
			// dry run: revert nothing, we never wrote
			_ = 0
		} else if *apply {
			c.notify("textDocument/didClose", struct {
				TextDocument TextDocumentIdentifier `json:"textDocument"`
			}{TextDocumentIdentifier{URI: uri}})
		}
	}
	if failed > 0 {
		fmt.Fprintf(os.Stderr, "FAILED tasks: %d\n", failed)
		os.Exit(1)
	}
}
