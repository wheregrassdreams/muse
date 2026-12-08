package platform

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"

)

var validKey = regexp.MustCompile(`^[a-f0-9]{64}$`)

type ImageCacheStore struct{ dir string }

func NewImageCacheStore(cacheRoot string) (*ImageCacheStore, error) {
	if cacheRoot == "" {
		return nil, errors.New("imagecache: cache root is required")
	}
	return &ImageCacheStore{dir: filepath.Join(cacheRoot, "images")}, nil
}

func (s *ImageCacheStore) Read(key string) ([]byte, error) {
	if !validKey.MatchString(key) {
		return nil, errors.New("imagecache: invalid cache key")
	}
	return os.ReadFile(filepath.Join(s.dir, key))
}

func (s *ImageCacheStore) Write(key string, data []byte) error {
	if !validKey.MatchString(key) {
		return errors.New("imagecache: invalid cache key")
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("imagecache: create cache directory: %w", err)
	}
	_, err := WriteAtomic(filepath.Join(s.dir, key), ".image-*.tmp", data, 0o600)
	return err
}

func (s *ImageCacheStore) Delete(key string) error {
	if !validKey.MatchString(key) {
		return errors.New("imagecache: invalid cache key")
	}
	if err := os.Remove(filepath.Join(s.dir, key)); errors.Is(err, os.ErrNotExist) {
		return nil
	} else {
		return err
	}
}
