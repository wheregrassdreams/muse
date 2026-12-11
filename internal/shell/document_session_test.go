package shell

import (
	"context"
	"github.com/egoist/mygo/ui"
	"github.com/wheregrassdreams/tarn/document"
	"github.com/wheregrassdreams/tarn/i18n"
	"github.com/wheregrassdreams/tarn/internal/shell/features/dialogs/document"
	searchui "github.com/wheregrassdreams/tarn/internal/shell/features/search/workspace"
	shellui "github.com/wheregrassdreams/tarn/internal/shell/workbench"
	"github.com/wheregrassdreams/tarn/platform"
	"github.com/wheregrassdreams/tarn/search"
	applicationvault "github.com/wheregrassdreams/tarn/vault"
	vaultfiles "github.com/wheregrassdreams/tarn/vault/files"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
	vaultindex "github.com/wheregrassdreams/tarn/vault/index"
	vaultwatch "github.com/wheregrassdreams/tarn/vault/watch"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func waitDocument(t *testing.T, tt *ui.Tester, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("document service did not reach expected state")
}

// openTestDocument routes through the pane opener used by workspace
// navigation, so the document feature receives the injected repositories.
func openTestDocument(t *testing.T, a *App, path string) {
	t.Helper()
	a.requestOpen(path)
	if got := a.documentPath(); got != path {
		t.Fatalf("opened document path = %q, want %q", got, path)
	}
}

func openTestSource(t *testing.T, a *App, source string) {
	openTestNote(t, a, document.NewRecord("", source, document.RevisionOf(source)))
}

func openTestNote(t *testing.T, a *App, note document.Record) {
	t.Helper()
	commands := a.noteEditor()
	if commands == nil {
		t.Fatal("note editor commands are unavailable")
	}
	if err := commands.Open(note, 0); err != nil {
		t.Fatal(err)
	}
}

func TestManagedUpdatedAtIsDebouncedAndKeepsCoreKeys(t *testing.T) {
	a, tt, _ := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("a changed note"); err != nil {
		t.Fatal(err)
	}
	if a.noteEditor().PersistenceState().MetadataDue.IsZero() {
		t.Fatal("content edit did not schedule updated_at")
	}
	time.Sleep(document.MetadataUpdateDelay + 10*time.Millisecond)
	tt.Frame()
	properties := document.InspectProperties(a.documentSource()).Properties
	for _, key := range []string{"type", "tags", "aliases", "created_at", "updated_at"} {
		if _, ok := properties.Get(key); !ok {
			t.Fatalf("managed metadata update omitted %q: %q", key, a.documentSource())
		}
	}
	if updatedAt, ok := properties.Get("updated_at"); !ok || updatedAt.Text == "" {
		t.Fatalf("updated_at was not set after debounce: %q", a.documentSource())
	}
	if due := a.noteEditor().PersistenceState().MetadataDue; !due.IsZero() {
		t.Fatalf("managed timestamp scheduled another metadata update: %v", due)
	}
	if !a.noteEditor().Undo() || a.noteEditor().Source() != "original" {
		t.Fatalf("Undo should restore the content and fold away managed metadata, got %q", a.noteEditor().Source())
	}
}

func TestTypingManagedTimestampKeepsCaretAndDoesNotRescheduleForever(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if !a.noteEditor().FocusCommands().Focused() {
		a.noteEditor().FocusCommands().Focus()
		tt.Frame()
	}
	before := a.noteEditor().NavigationCommands().Caret()
	tt.Type("x")
	tt.Frame()
	if got := a.noteEditor().NavigationCommands().Caret(); got <= before {
		t.Fatalf("typed character did not advance caret: before=%d after=%d", before, got)
	}
	preMetadataSource := a.documentSource()
	preMetadataCaret := a.noteEditor().NavigationCommands().Caret()
	waitDocument(t, tt, func() bool {
		return a.noteEditor().PersistenceState().MetadataDue.IsZero() && strings.Contains(a.documentSource(), "updated_at:")
	})
	postMetadataSource := a.documentSource()
	metadataPrefix := strings.Index(postMetadataSource, preMetadataSource)
	if metadataPrefix < 0 {
		t.Fatalf("managed metadata did not preserve the body: before=%q after=%q", preMetadataSource, postMetadataSource)
	}
	if got, want := a.noteEditor().NavigationCommands().Caret(), preMetadataCaret+metadataPrefix; got != want {
		t.Fatalf("managed metadata changed the caret's body position: got=%d want=%d (prefix=%d)", got, want, metadataPrefix)
	}
	if !a.noteEditor().FocusCommands().Focused() {
		t.Fatal("managed metadata update stole editor focus")
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	stable := string(saved)
	time.Sleep(2 * document.MetadataUpdateDelay)
	tt.Frame()
	saved, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != stable {
		t.Fatalf("managed timestamp kept autosaving: first=%q second=%q", stable, saved)
	}
	if due := a.noteEditor().PersistenceState().MetadataDue; !due.IsZero() {
		t.Fatalf("managed timestamp scheduled a repeat update: %v", due)
	}
}

func TestTryMergeExternalChangesSavesNonOverlappingEdits(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "merge.md")
	base := "line one\nline two\nline three\n"
	if err := os.WriteFile(path, []byte(base), 0o640); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.setDependencies(Dependencies{NavIcons: &memoryNavIconRepository{values: make(map[string]map[string]string)}})
	withDocumentPorts(t, a)
	openTestDocument(t, a, path)
	if err := a.noteEditor().ReplaceUser("local line one\nline two\nline three\n"); err != nil {
		t.Fatal(err)
	}
	external := "line one\nline two\nexternal line three\n"
	if err := os.WriteFile(path, []byte(external), 0o640); err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
	outcome, err := a.documentWorkflows().TryMergeExternalChanges()
	if err != nil || outcome != document.MergeSaved {
		t.Fatal("non-overlapping edits were not merged")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "local line one") || !strings.Contains(string(data), "external line three") || a.noteEditor().Snapshot().Dirty {
		t.Fatalf("merged file is incomplete or still dirty: dirty=%v source=%q", a.noteEditor().Snapshot().Dirty, data)
	}
	if state := a.noteEditor().PersistenceState(); state.Revision != document.RevisionOf(string(data)) || state.BaseSource != string(data) {
		t.Fatalf("successful merge did not adopt the saved revision as its new baseline: %#v", state)
	}
}

func TestTryMergeExternalChangesPreservesDirtyBufferWhenDiskChangesAgain(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	path := filepath.Join(t.TempDir(), "merge-race.md")
	base := "line one\nline two\nline three\n"
	if err := os.WriteFile(path, []byte(base), 0o640); err != nil {
		t.Fatal(err)
	}
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	repository := &changeBeforeSaveRepository{
		Repository: store,
		path:       path,
		source:     "line one\nline two\nconcurrent line three\n",
	}
	a := New()
	a.setDependencies(Dependencies{
		Documents: repository, Recovery: store, History: store,
		NavIcons: &memoryNavIconRepository{values: make(map[string]map[string]string)},
	})
	openTestDocument(t, a, path)
	if err := a.noteEditor().ReplaceUser("local line one\nline two\nline three\n"); err != nil {
		t.Fatal(err)
	}
	external := "line one\nline two\nexternal line three\n"
	if err := os.WriteFile(path, []byte(external), 0o640); err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.OpenConflict})
	if outcome, err := a.documentWorkflows().TryMergeExternalChanges(); err == nil || outcome == document.MergeSaved {
		t.Fatal("merge unexpectedly overwrote a concurrent disk change")
	}
	disk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	buffer := a.documentSource()
	if string(disk) != repository.source || !strings.Contains(buffer, "local line one") || !strings.Contains(buffer, "external line three") || !a.noteEditor().Snapshot().Dirty || !a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("concurrent conflict lost data: disk=%q buffer=%q dirty=%v conflict=%v", disk, buffer, a.noteEditor().Snapshot().Dirty, a.dialogs.documentDialogs.IsConflictOpen())
	}
	if state := a.noteEditor().PersistenceState(); state.Revision != document.RevisionOf(external) || state.BaseSource != external {
		t.Fatalf("merge race did not retain the last observed disk baseline: %#v", state)
	}
}

type changeBeforeSaveRepository struct {
	document.Repository
	path   string
	source string
}

func (r *changeBeforeSaveRepository) Save(path, source string, expected document.Revision) (document.Revision, error) {
	if path == r.path {
		if err := os.WriteFile(path, []byte(r.source), 0o640); err != nil {
			return "", err
		}
	}
	return r.Repository.Save(path, source, expected)
}

type memoryNavIconRepository struct{ values map[string]map[string]string }

var _ vaulticons.NavigationIconRepository = (*memoryNavIconRepository)(nil)

func (r *memoryNavIconRepository) LoadVault(root string) (map[string]string, error) {
	items := make(map[string]string)
	for key, value := range r.values[root] {
		items[key] = value
	}
	return items, nil
}

func (r *memoryNavIconRepository) SaveVault(root string, icons map[string]string) error {
	items := make(map[string]string)
	for key, value := range icons {
		items[key] = value
	}
	r.values[root] = items
	return nil
}
func runtimeFixture(t *testing.T) (*App, *ui.Tester, string) {
	return runtimeFixtureWithNotes(t, nil)
}

func runtimeFixtureWithNotes(t *testing.T, notes map[string]string) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "note.md")
	if err := os.WriteFile(path, []byte("original"), 0640); err != nil {
		t.Fatal(err)
	}
	for rel, source := range notes {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(source), 0644); err != nil {
			t.Fatal(err)
		}
	}
	return runtimeFixtureAt(t, root, path)
}

func runtimeFixtureAt(t *testing.T, root, path string) (*App, *ui.Tester, string) {
	t.Helper()
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	t.Setenv("TARN_CACHE_DIR", t.TempDir())
	a := New()
	configureVaultPorts(t, a)
	withDocumentPorts(t, a)
	a.setWorkspace(root)
	a.requestOpen(path)
	tt := ui.NewTester(a.View, 1200, 800)
	tt.Frame()
	t.Cleanup(func() {
		v := a.workspace.vault
		if v != nil {
			if err := v.Close(); err != nil {
				t.Errorf("close vault session: %v", err)
			}
		}
	})
	waitDocument(t, tt, func() bool {
		return a.workspace.vault != nil && a.workspace.vaultSnapshot.Ready && (a.workspace.vaultSnapshot.SearchAvailable || a.workspace.vaultSnapshot.Search.Error != "")
	})
	return a, tt, path
}

type nativeUITestSearchReconciler struct {
	store applicationvault.SearchIndexStore
}

func (r nativeUITestSearchReconciler) OpenAndReconcile(ctx context.Context, root string, corpus search.Corpus) (*search.Index, error) {
	index, err := r.store.Open(root)
	if err != nil {
		return nil, err
	}
	if err := index.ReconcileCorpus(ctx, corpus); err != nil {
		_ = index.Close()
		return nil, err
	}
	return index, nil
}

func (r nativeUITestSearchReconciler) Reconcile(ctx context.Context, root string, current *search.Index, corpus search.Corpus) (*search.Index, error) {
	if current == nil {
		return r.OpenAndReconcile(ctx, root, corpus)
	}
	return current, current.ReconcileCorpus(ctx, corpus)
}

func configureVaultPorts(t *testing.T, a *App) {
	t.Helper()
	store, err := platform.NewVaultSearchStore(filepath.Join(t.TempDir(), "search"))
	if err != nil {
		t.Fatal(err)
	}
	imageCache, err := platform.NewImageCacheStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.setDependencies(Dependencies{
		DocumentMetadata:      platform.NewFileMetadataReader(),
		ImageCacheStore:       imageCache,
		ImageLocalFiles:       platform.NewLocalImageFiles(),
		NavIcons:              &memoryNavIconRepository{values: make(map[string]map[string]string)},
		VaultSearchReconciler: nativeUITestSearchReconciler{store: store},
		NewVaultIndex: func(root string) (applicationvault.IndexPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultindex.New(source), nil
		},
		NewVaultCatalog: func(root string) (applicationvault.CatalogPort, error) {
			source, err := platform.NewVaultIndexSource(root)
			if err != nil {
				return nil, err
			}
			return vaultfiles.New(source), nil
		},
		NewWatcher: func(root string) (applicationvault.WatcherPort, error) {
			backend, err := platform.NewWatcherBackend()
			if err != nil {
				return nil, err
			}
			return vaultwatch.New(root, backend, platform.NewDirectoryAccess())
		},
	})
}

func runtimeFixtureCopy(t *testing.T, sourceRoot string) (*App, *ui.Tester, string) {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(sourceRoot, func(source string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(sourceRoot, source)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dest := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0755)
		}
		data, err := os.ReadFile(source)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return runtimeFixtureAt(t, root, filepath.Join(root, "Home.md"))
}
func TestAutosaveAndRecoveryHistory(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("edited 中文"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool { return !a.noteEditor().Snapshot().Dirty })
	data, _ := os.ReadFile(path)
	if !strings.HasSuffix(string(data), "\n\nedited 中文") {
		t.Fatalf("saved %q", data)
	}
	if !strings.Contains(string(data), "updated_at:") {
		t.Fatalf("autosave omitted managed timestamp: %q", data)
	}
	history, err := a.noteEditor().ListHistory(path)
	if err != nil || len(history) == 0 {
		t.Fatalf("history %v %v", history, err)
	}
	d, err := a.noteEditor().ReadHistory(path, history[0].ID)
	if err != nil || d.Source != "original" {
		t.Fatalf("history content %v %v", d, err)
	}
}
func TestAutosaveDoesNotOverwriteExternalChange(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("my unsaved edits"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("external content"), 0640); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool { return a.noteEditor().PersistenceState().ConflictPath != "" })
	runtimeShot(t, tt, "document-conflict")
	data, _ := os.ReadFile(path)
	if string(data) != "external content" {
		t.Fatalf("overwritten %q", data)
	}
	if !hasDocumentBody(a.documentSource(), "my unsaved edits") || !a.noteEditor().Snapshot().Dirty {
		t.Fatalf("lost current edits: source=%q dirty=%v", a.documentSource(), a.noteEditor().Snapshot().Dirty)
	}
	draft, err := a.noteEditor().ReadDraft(path)
	if err != nil || !hasDocumentBody(draft.Text, "my unsaved edits") {
		t.Fatalf("recovery %v %v", draft, err)
	}
	a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.CloseConflict})
	a.save()
	data, _ = os.ReadFile(path)
	if string(data) != "external content" {
		t.Fatal("manual save bypassed revision check")
	}
}
func TestCleanExternalEditReloadsAndIndexFindsIt(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := os.WriteFile(path, []byte("external UNIQUE123"), 0640); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { return a.documentSource() == "external UNIQUE123" })
	if a.noteEditor().Snapshot().Dirty {
		t.Fatal("external reload marked dirty")
	}
	if _, err := a.workspace.vault.Query(applicationvault.QueryRequest{Text: "UNIQUE123", Literal: false, ActivePath: a.documentPath(), ActiveSource: a.diskSource()}); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if len(a.workspace.vaultSnapshot.Search.Hits) != 1 {
		t.Fatal("index did not refresh")
	}
	if a.noteEditor().PersistenceState().Revision != document.RevisionOf(a.diskSource()) {
		t.Fatal("baseline stale")
	}
}

func TestExternalReconciliationReadsRepositoryAcrossIndexGap(t *testing.T) {
	a, _, path := runtimeFixture(t)
	externalSource := "external revision during catalog refresh"
	if err := os.WriteFile(path, []byte(externalSource), 0o640); err != nil {
		t.Fatal(err)
	}

	// Simulate the vault catalog temporarily being unavailable during a
	// rescan. The active file still exists, so reconciliation must consult the
	// document repository instead of treating a missing catalog row as deletion.
	session := a.workspace.vault
	a.workspace.vault = nil
	if _, err := a.documentWorkflows().ReconcileCurrent(path, filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}
	a.workspace.vault = session

	if got := a.documentSource(); got != externalSource {
		t.Fatalf("active buffer after repository reconciliation = %q, want %q", got, externalSource)
	}
	if a.noteEditor().PersistenceState().ConflictPath != "" || a.dialogs.documentDialogs.IsConflictOpen() {
		t.Fatalf("existing file was reported as missing: state=%+v", a.noteEditor().PersistenceState())
	}
}

func TestUntitledDraftSurvivesRecreatingApp(t *testing.T) {
	t.Setenv("TARN_CONFIG_DIR", t.TempDir())
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	if err := a.noteEditor().ReplaceUser("unsaved untitled"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	tt := ui.NewTester(a.View, 1200, 800)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	b := NewWithDependencies(Dependencies{Documents: store, Recovery: store, History: store})
	drafts, err := b.noteEditor().ListDrafts()
	if err != nil || len(drafts) != 1 || !hasDocumentBody(drafts[0].Text, "unsaved untitled") {
		t.Fatalf("draft not recovered: drafts=%+v err=%v state=%+v source=%q", drafts, err, a.noteEditor().PersistenceState(), a.noteEditor().Source())
	}
}

func withDocumentPorts(t *testing.T, a *App) {
	t.Helper()
	store := platform.NewDocumentStore(filepath.Join(t.TempDir(), "recovery"))
	a.setDependencies(Dependencies{Documents: store, Recovery: store, History: store})
}

func expireAutosave(a *App) {
	time.Sleep(document.AutosaveDelay + 10*time.Millisecond)
}

func refreshVaultSearchForTest(t *testing.T, a *App, tt *ui.Tester) {
	t.Helper()
	if a.workspace.vault == nil {
		t.Fatal("vault search is unavailable")
	}
	query, literal := a.features.workspaceSearch.Query(), a.features.workspaceSearch.Mode() == searchui.Literal
	if _, err := a.workspace.vault.Query(applicationvault.QueryRequest{Text: query, Literal: literal, ActivePath: a.documentPath(), ActiveSource: a.documentSource()}); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && a.workspace.vaultSnapshot.Search.Query == query && a.workspace.vaultSnapshot.Search.Literal == literal
	})
}

func TestIndexedWorkspaceSearchAndAliasNavigation(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("unsaved-buffer-only"); err != nil {
		t.Fatal(err)
	}
	if doc, ok := a.workspace.vault.Document("note.md"); !ok || doc.Source != "original" {
		t.Fatalf("editor buffer leaked into persistent metadata snapshot: %#v", doc)
	}
	openTestNote(t, a, document.NewRecord(path, "original", document.RevisionOf("original")))
	target := filepath.Join(filepath.Dir(path), "target.md")
	if err := os.WriteFile(target, []byte("---\naliases: [Second]\n---\n# Section\n\nneedle-unique-abc\n"), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { _, ok := a.workspace.vault.ResolveLink("note.md", "Second#Section"); return ok })
	a.togglePanel(shellui.SurfaceSearch)
	a.openWorkspaceSearch()
	a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "needle-unique-abc"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool { return len(a.workspace.vaultSnapshot.Search.Hits) == 1 })
	if err := tt.Click("字面量"); err != nil {
		t.Fatalf("switch to literal mode: %v", err)
	}
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return a.workspace.vaultSnapshot.Search.Literal && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if err := tt.Click("全文"); err != nil {
		t.Fatalf("switch to full-text mode: %v", err)
	}
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Literal && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	runtimeShot(t, tt, "vault-search-modal")
	hit := a.workspace.vaultSnapshot.Search.Hits[0]
	commands := a.noteEditor()
	input := searchui.InputSnapshot{
		Query: a.features.workspaceSearch.Query(), Literal: a.features.workspaceSearch.Mode() == searchui.Literal,
		ActivePath: a.documentPath(), ActiveRevision: string(commands.PersistenceState().Revision),
		ActiveSource: commands.Source(),
	}
	searchHost := a.features.workspaceSearch
	outcome := searchHost.Navigate(searchui.NewVaultSearchPort(a.workspace.vault), a.documents.repository, input, hit,
		a.documentPath(), commands.PersistenceState().Revision, time.Now())
	if outcome.Kind != searchui.OutcomeNavigate {
		t.Fatalf("search navigation outcome = %+v", outcome)
	}
	a.requestOpen(outcome.Path)
	waitDocument(t, tt, func() bool { return a.documentPath() == target })
	if a.documentPath() != target {
		t.Fatalf("search opened %q", a.documentPath())
	}
	a.requestOpen(path)
	if !a.indexedLink("Second#Section") || a.documentPath() != target {
		t.Fatal("alias/heading link did not navigate")
	}
}

func TestWorkspaceSearchCoversNestedNotesAndTracksUpdatesAndDeletion(t *testing.T) {
	a, tt, rootNote := runtimeFixtureCopy(t, filepath.Join("..", "..", "testdata", "vault-fixture"))
	root := filepath.Dir(rootNote)
	nested := filepath.Join(root, "Projects", "Atlas", "Overview.md")
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok
	})
	a.openWorkspaceSearch()
	a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "vaultfixturedeepsearchunique"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	if got := a.workspace.vaultSnapshot.Search.Hits[0].Path; got != "Projects/Atlas/Overview.md" {
		t.Fatalf("deep note search result path = %q", got)
	}

	original, err := os.ReadFile(nested)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(original), "vaultfixturedeepsearchunique", "vaultfixturedeepsearchupdated", 1)
	if err := os.WriteFile(nested, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		doc, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return ok && strings.Contains(doc.Source, "vaultfixturedeepsearchupdated")
	})
	a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "vaultfixturedeepsearchupdated"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 1
	})
	a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "vaultfixturedeepsearchunique"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 0
	})

	if err := os.Remove(nested); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		_, ok := a.workspace.vault.Document("Projects/Atlas/Overview.md")
		return !ok
	})
	a.features.workspaceSearch.Apply(searchui.Action{Kind: searchui.QueryChanged, Query: "vaultfixturedeepsearchupdated"})
	refreshVaultSearchForTest(t, a, tt)
	waitDocument(t, tt, func() bool {
		return !a.workspace.vaultSnapshot.Search.Busy && len(a.workspace.vaultSnapshot.Search.Hits) == 0
	})
}

func TestHistoryRestoreDoesNotOverwriteOriginal(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	if err := a.noteEditor().ReplaceUser("updated"); err != nil {
		t.Fatal(err)
	}
	a.save()
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	historyEntries, err := a.noteEditor().ListHistory(path)
	if err != nil {
		t.Fatal(err)
	}
	a.dialogs.documentDialogs.OpenHistory(path, historyEntries)
	tt.Frame()
	runtimeShot(t, tt, "document-history")
	history := a.dialogs.documentDialogs.HistoryEntries()
	if len(history) == 0 {
		t.Fatal("history list is empty")
	}
	h := history[0]
	label := i18n.DocumentHistoryVersionLabel(h.CreatedAt.Local(), string(h.Revision)[:8])
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.documentPath() != "" || a.documentSource() != "original" || !a.noteEditor().Snapshot().Dirty {
		t.Fatalf("restore path=%q source=%q dirty=%v", a.documentPath(), a.documentSource(), a.noteEditor().Snapshot().Dirty)
	}
	data, _ := os.ReadFile(path)
	if string(data) != string(original) {
		t.Fatal("history restore overwrote original file")
	}
}
func TestPausedAutosaveKeepsBaseline(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	revision := a.noteEditor().PersistenceState().Revision
	a.noteEditor().SetConflict(path)
	if err := a.noteEditor().ReplaceUser("local edits"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if a.noteEditor().PersistenceState().Revision != revision || !a.noteEditor().Snapshot().Dirty {
		t.Fatal("paused save changed baseline/dirty state")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "original" {
		t.Fatal("paused save wrote disk")
	}
}

func runtimeShot(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	dir := os.Getenv("TARN_UI_SHOTS")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestBacklinkUIAndExternalDeletion(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	target := filepath.Join(filepath.Dir(path), "target.md")
	if err := os.WriteFile(target, []byte("# Target\n\nbody"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("[[Target]]"), 0640); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { return len(a.workspace.vault.Backlinks("target.md")) == 1 })
	a.requestOpen(target)
	a.openLinks()
	tt.Frame()
	waitDocument(t, tt, func() bool { return !a.workspace.vaultSnapshot.LinksBusy })
	if len(a.workspace.vaultSnapshot.Incoming) != 1 || a.workspace.vaultSnapshot.Incoming[0].Source != "note.md" {
		t.Fatal("wrong backlink results")
	}
	runtimeShot(t, tt, "backlinks")
	if err := tt.Click("反向链接：note.md"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.documentPath() != path {
		t.Fatal("backlink did not navigate")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) && a.noteEditor().PersistenceState().ConflictPath != path {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.noteEditor().PersistenceState().ConflictPath != path {
		t.Fatalf("external deletion was not surfaced: conflict=%q current=%q vault=%+v", a.noteEditor().PersistenceState().ConflictPath, a.documentPath(), a.workspace.vault.Snapshot())
	}
	a.dialogs.documentDialogs.Apply(documentdialogs.Action{Kind: documentdialogs.CloseConflict})
	if err := a.noteEditor().ReplaceUser("keep after deletion"); err != nil {
		t.Fatal(err)
	}
	expireAutosave(a)
	waitDocument(t, tt, func() bool {
		state := a.noteEditor().PersistenceState()
		return !state.IsSaving() && state.AutosaveDue.IsZero()
	})
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("autosave recreated externally deleted file")
	}
	d, err := a.noteEditor().ReadDraft(path)
	if err != nil || !hasDocumentBody(d.Text, "keep after deletion") {
		t.Fatalf("deleted document draft missing: draft=%+v err=%v state=%+v source=%q", d, err, a.noteEditor().PersistenceState(), a.noteEditor().Source())
	}
}

func hasDocumentBody(source, body string) bool {
	return source == body || strings.HasSuffix(source, "\n\n"+body)
}

func TestEditorChangesUpdateSharedBacklinkIndex(t *testing.T) {
	a, tt, _ := runtimeFixtureWithNotes(t, map[string]string{"Target.md": "# Target\n"})
	if err := a.noteEditor().ReplaceUser("[[Target]]"); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return len(a.workspace.vault.Backlinks("Target.md")) == 1
	})

	if err := a.noteEditor().ReplaceUser("No internal link"); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool {
		return len(a.workspace.vault.Backlinks("Target.md")) == 0
	})
	if got := a.workspace.vault.Outgoing("note.md"); len(got) != 0 {
		t.Fatalf("editor source snapshot left stale outgoing links: %+v", got)
	}
}

func TestIndexedCRLFHeadingOffsets(t *testing.T) {
	a, tt, path := runtimeFixture(t)
	target := filepath.Join(filepath.Dir(path), "crlf.md")
	raw := "# Top\r\n\r\nfirst\r\n\r\n## Second\r\n\r\nbody\r\n"
	if err := os.WriteFile(target, []byte(raw), 0644); err != nil {
		t.Fatal(err)
	}
	waitDocument(t, tt, func() bool { _, ok := a.workspace.vault.ResolveLink("note.md", "crlf#Second"); return ok })
	if !a.indexedLink("crlf#Second") {
		t.Fatal("link did not resolve")
	}
	tt.Frame()
	// The rendered heading hides its marker, so navigation lands on the
	// heading's first visible caret stop rather than on the "## " prefix.
	want := strings.Index(a.documentSource(), "Second")
	if a.noteEditor().NavigationCommands().Caret() != want {
		t.Fatalf("caret=%d want=%d", a.noteEditor().NavigationCommands().Caret(), want)
	}
	// The same target in the active CRLF buffer must use the same conversion.
	a.noteEditor().NavigationCommands().Select(0, 0)
	a.indexedLink("#Second")
	tt.Frame()
	if a.noteEditor().NavigationCommands().Caret() != want {
		t.Fatal("same-file CRLF offset drift")
	}
}
