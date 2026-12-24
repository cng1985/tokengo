#!/bin/sh
set -eu
umask 077
usage(){ echo '用法: tokengo.sh {start|stop|restart|status|logs}'; exit 2; }
[ "$#" -eq 1 ] || usage
case "$1" in start|stop|restart|status|logs) ;; *) usage;; esac
cd "$(dirname "$0")"
if [ ! -f tokengo ] && [ "$(basename "$PWD")" = scripts ]; then cd ..; fi
root=$(pwd -P)
if [ -d /run/systemd/system ]; then
  state=$(systemctl show tokengo.service -p LoadState --value) || { echo '无法查询 systemd' >&2; exit 1; }
  case "$state" in
    loaded)
      unit=$(systemctl show tokengo.service -p WorkingDirectory --value)
      [ "$unit" = "$root" ] || { echo "tokengo.service 指向 $unit" >&2; exit 1; }
      if [ "$1" = logs ]; then exec journalctl -u tokengo.service -n 100 -f; fi
      exec systemctl "$1" tokengo.service;;
    not-found) ;;
    *) echo "Unit 状态异常 $state" >&2; exit 1;;
  esac
fi
mkdir -p run logs
log=logs/tokengo.log
pidfile=run/tokengo.pid
if [ "$1" = logs ]; then touch "$log"; exec tail -n 100 -F "$log"; fi
exec 9>run/control.lock
flock -x 9
identity(){
  [ "$(readlink "/proc/$1/exe")" = "$root/tokengo" ] &&
  [ "$(readlink "/proc/$1/cwd")" = "$root" ] &&
  awk '{print $22}' "/proc/$1/stat" 2>/dev/null
}
running(){
  [ -s "$pidfile" ] && read -r pid stamp < "$pidfile" || return 1
  case "$pid" in ''|*[!0-9]*) return 1;; esac
  [ -n "$stamp" ] && [ "$(identity "$pid")" = "$stamp" ]
}
start(){
  if running; then echo "运行中 $pid"; return 0; fi
  [ -x ./tokengo ] || { echo '找不到可执行文件 tokengo' >&2; exit 1; }
  nohup ./tokengo </dev/null >>"$log" 2>&1 9>&- &
  pid=$!
  sleep 1
  stamp=$(identity "$pid") || { echo '启动失败，请查看日志' >&2; exit 1; }
  printf '%s %s\n' "$pid" "$stamp" > "$pidfile"
  echo "已启动 $pid"
}
stop(){
  if ! running; then echo '已停止'; return 0; fi
  kill -TERM "$pid"
  n=0
  while running; do
    [ "$n" -lt 40 ] || { echo '停止超时，保留进程记录' >&2; exit 1; }
    sleep 1; n=$((n+1))
  done
  : > "$pidfile"
  echo '已停止'
}
case "$1" in
 start) start;;
 stop) stop;;
 restart) stop; start;;
 status) if running; then echo "运行中 $pid"; else echo '已停止'; exit 3; fi;;
esac
