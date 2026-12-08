//go:build nofonts

// Package fonts offers the hook the app calls at startup. With the nofonts
// build tag nothing is embedded: the document falls back to the faces the
// machine has, trading the bundled look for about 30 MB of binary size.
package fonts

// Family names the family the default build registers. Here it is only a name
// in the font chain, resolved if the machine happens to have it.
const Family = "HarmonyOS Sans SC"

// Register does nothing: there are no faces to add.
func Register() {}
