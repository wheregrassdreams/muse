package naviconpicker

import (
	"errors"

	"github.com/wheregrassdreams/tarn/i18n"
	vaulticons "github.com/wheregrassdreams/tarn/vault/iconpreferences"
)

// NativePorts are the filesystem and shell capabilities needed by the native
// navigation-icon feature. The feature adapts the application vault service
// to its path-relative preference contract and owns localized notices.
type NativePorts struct {
	Repository vaulticons.NavigationIconRepository
	// Store, when set, is the per-vault choice store the picker writes
	// through instead of building one from Repository. A caller that also
	// reads the choices elsewhere (the sidebar's type rows) shares this
	// instance, so both see one cache and one saved map.
	Store        *vaulticons.IconPreferences
	VaultRoot    func() string
	RelativePath func(absolutePath string) (itemPath string, ok bool)
	Invalidate   func()
	Notify       func(string)
}

type nativePreferences struct {
	store *vaulticons.IconPreferences
	root  func() string
}

func NewNativeHost(ports NativePorts) *Controller {
	var preferences Preferences
	if store := ports.Store; store != nil {
		preferences = nativePreferences{store: store, root: ports.VaultRoot}
	} else if ports.Repository != nil {
		if store, err := vaulticons.NewIconPreferences(ports.Repository); err == nil {
			preferences = nativePreferences{store: store, root: ports.VaultRoot}
		}
	}
	return NewController(Ports{
		Preferences: preferences, RelativePath: ports.RelativePath,
		Invalidate: ports.Invalidate,
		Notify: func(notice Notice) {
			if ports.Notify == nil {
				return
			}
			switch notice.Kind {
			case PreferencesUnavailable:
				ports.Notify(i18n.CommonOpenIconSettingsError("navigation icon storage is not configured"))
			case PreferenceSaveFailed:
				if notice.Err != nil {
					ports.Notify(i18n.CommonSaveIconError(notice.Err.Error()))
				}
			case PreferenceUpdated:
				ports.Notify(i18n.NavigationIconUpdated())
			}
		},
	})
}

func (p nativePreferences) Get(path string) string {
	if p.store == nil || p.root == nil {
		return ""
	}
	return p.store.Get(p.root(), path)
}

func (p nativePreferences) Set(path, id string) error {
	if p.store == nil || p.root == nil {
		return errors.New("navigation icon storage is not configured")
	}
	return p.store.Set(p.root(), path, id)
}

func (p nativePreferences) Delete(path string) error {
	if p.store == nil || p.root == nil {
		return errors.New("navigation icon storage is not configured")
	}
	return p.store.Delete(p.root(), path)
}
