//go:build !linux

package appstore

import "fmt"

func pathBlockRdev(string) (uint64, error) {
	return 0, fmt.Errorf("仅支持 Linux 块设备")
}
