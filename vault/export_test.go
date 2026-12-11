package vault

// SetCatalogForTest swaps the session's catalog port for concurrency tests.
func (s *VaultSession) SetCatalogForTest(wrap func(CatalogPort) CatalogPort) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.catalog = wrap(s.catalog)
}
