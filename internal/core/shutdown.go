package core

import "sync/atomic"

// shuttingDown 进程优雅退出标记：SIGTERM/SIGINT 处理器入口置位。systemd 停止
// 本 unit 时信号先于一切到达，自重启逻辑据此区分「systemctl 失败是因为
// systemd 正在停止我们（restart 任务已排队，优雅退出即可）」与「确实没有
// systemd（需要 exec 换镜像自重启）」。
var shuttingDown atomic.Bool

// MarkShuttingDown 标记进程进入优雅退出流程（信号处理器调用，幂等）。
func MarkShuttingDown() { shuttingDown.Store(true) }

// IsShuttingDown 返回进程是否已进入优雅退出流程。
func IsShuttingDown() bool { return shuttingDown.Load() }
