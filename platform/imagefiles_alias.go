package platform

import "github.com/wheregrassdreams/tarn/platform/imagefiles"

// LocalImageFiles and NewLocalImageFiles keep the flat platform API while the
// implementation lives in platform/imagefiles and keeps markdown/images out of
// the platform root.
type LocalImageFiles = imagefiles.LocalImageFiles

func NewLocalImageFiles() *LocalImageFiles { return imagefiles.NewLocalImageFiles() }
