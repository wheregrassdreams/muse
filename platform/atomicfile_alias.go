package platform

import (
	"io/fs"

	"github.com/wheregrassdreams/tarn/platform/atomicfile"
)

type AtomicStage = atomicfile.AtomicStage

const (
	CreateTemp = atomicfile.CreateTemp
	ChmodTemp  = atomicfile.ChmodTemp
	WriteTemp  = atomicfile.WriteTemp
	SyncTemp   = atomicfile.SyncTemp
	CloseTemp  = atomicfile.CloseTemp
	RenameFile = atomicfile.RenameFile
)

func WriteAtomic(path, pattern string, data []byte, perm fs.FileMode) (AtomicStage, error) {
	return atomicfile.WriteAtomic(path, pattern, data, perm)
}
