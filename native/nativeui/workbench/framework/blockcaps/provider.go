package blockcaps

// Rect is a neutral rectangle for the shell to anchor chrome to. The framework
// does not import the toolkit; the shell converts this to its own rectangle.
type Rect struct {
	X, Y, W, H float32
}

// Target identifies a block to a Provider: what the caller believes it is, the
// source it covers, and where it is on screen. Kind is a claim the provider
// checks, not a lookup key: the source range is what finds the block.
type Target struct {
	Kind   Kind
	Source Range
	Rect   Rect
}

// Provider answers a block's capabilities. The editor supplies one to the
// surface that owns it; the chrome that asks (the block menu today, a preview
// or a tooltip later) holds that value and never imports the editor. A
// provider that cannot find a block returns an empty value, so the caller's
// fallback is always the default behaviour.
type Provider func(Target) Capabilities
