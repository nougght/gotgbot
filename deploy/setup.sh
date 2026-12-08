
if command -v task >/dev/null && task --version | grep -q "$TASK_VERSION"; then
  echo "task already installed"
else
#  curl -fsSL "https://github.com/go-task/task/releases/download/v$TASK_VERSION/task_linux_$arch.tar.gz" \
#    | tar -C /usr/local/bin -xz task
  curl -1sLf 'https://dl.cloudsmith.io/public/task/task/setup.deb.sh' | sudo -E bash
  apt install task

fi

task up