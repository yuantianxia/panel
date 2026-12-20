//go:build !unix

package appstore

import "os"

// preserveFileOwner Windows 无 chown 语义，占位保持跨平台编译。
func preserveFileOwner(path string, info os.FileInfo) {}
