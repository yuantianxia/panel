//go:build linux

package appstore

import (
	"fmt"
	"os"
	"syscall"
)

func pathBlockRdev(path string) (uint64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeDevice == 0 || info.Mode()&os.ModeCharDevice != 0 {
		return 0, nil
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, fmt.Errorf("无法解析设备号")
	}
	return uint64(stat.Rdev), nil
}
