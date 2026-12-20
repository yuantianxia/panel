//go:build unix

package appstore

import (
	"os"
	"syscall"
)

// preserveFileOwner rename 覆盖会把文件属主换成 root；恢复原属主避免
// 应用进程读不了自己的配置文件（脚本应用常以非 root 用户运行）。
func preserveFileOwner(path string, info os.FileInfo) {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		_ = os.Chown(path, int(st.Uid), int(st.Gid))
	}
}
