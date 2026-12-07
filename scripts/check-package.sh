#!/usr/bin/env bash
# upk 打包前置检查：双架构二进制、前端产物、图标、ugcli check
# 注意：Windows(Git Bash) 下直接 bash 运行即可；Linux 打包机上请先 chmod +x scripts/check-package.sh
set -euo pipefail
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    # Windows 文件系统无 UNIX 执行位，仅检查存在性
    test -f mixiavault/rootfs_amd64/bin/mixiavault
    test -f mixiavault/rootfs_amd64/bin/mixiavault-bin
    ;;
  *)
    test -x mixiavault/rootfs_amd64/bin/mixiavault
    test -x mixiavault/rootfs_amd64/bin/mixiavault-bin
    ;;
esac
test -f mixiavault/rootfs_common/www/index.html
test -f mixiavault/rootfs_common/icon.png
ugcli check --path mixiavault
echo "check-package: all checks passed"
