// mixia-launcher 清除 UGOS 注入的 GODEBUG 后 exec 真后端。
//
// UGOS systemd 沙箱未挂载 /bin，shell 启动脚本会 203/EXEC；
// 系统还会注入 GODEBUG=tlskyber=0，Go 1.24+ runtime 遇到未知选项直接 fatal。
// 本启动器以 Go 1.23 构建（tlskyber 当时仍合法），负责清变量并原样转发参数。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

func main() {
	_ = os.Unsetenv("GODEBUG")
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "launcher: resolve executable:", err)
		os.Exit(1)
	}
	target := filepath.Join(filepath.Dir(self), "mixiavault-bin")
	argv := append([]string{target}, os.Args[1:]...)
	if err := syscall.Exec(target, argv, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "launcher: exec:", err)
		os.Exit(1)
	}
}