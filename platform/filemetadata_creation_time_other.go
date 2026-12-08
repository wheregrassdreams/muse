//go:build !darwin

package platform

import (
	"os"
	"time"
)

func creationTime(os.FileInfo) time.Time { return time.Time{} }
