# Manual Test 02 — `start` command

Проверяем, что `runc-lite start` (после `create`) запускает init-процесс и обновляет состояние.

## Подготовка окружения
Повтори базовые шаги из теста 01 (см. `manual-tests/01-create.md`), либо быстро разверни окружение:
1. Убедись в наличии бинаря: `export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}`.
2. Подготовь временные директории:
   ```bash
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   ```
3. Создай bundle (используем BusyBox rootfs):
   ```bash
   mkdir -p "$TEST_ROOT/bundle/rootfs/bin"
   cp "$(command -v busybox)" "$TEST_ROOT/bundle/rootfs/bin/busybox"
   (cd "$TEST_ROOT/bundle/rootfs/bin" && ln -sf busybox sh)
   mkdir -p "$TEST_ROOT/bundle/rootfs"/{proc,sys,tmp,dev}
   cat >"$TEST_ROOT/bundle/config.json" <<'JSON'
   {
     "ociVersion": "1.0.2",
     "process": {
       "args": ["/bin/sh", "-c", "sleep 1000"],
       "cwd": "/",
       "env": ["PATH=/bin:/sbin:/usr/bin:/usr/sbin"],
       "user": {"uid": 0, "gid": 0, "additionalGids": [0]}
     },
     "root": {"path": "rootfs", "readonly": false},
     "linux": {
       "namespaces": [
         {"type": "mount"},
         {"type": "pid"},
         {"type": "network"},
         {"type": "ipc"},
         {"type": "uts"},
         {"type": "cgroup"}
       ]
     }
   }
   JSON
   ```

> **Примечание:** для ручных проверок можно использовать системный `/sys/fs/cgroup`, но безопаснее смонтировать отдельный `cgroup2`: `mkdir -p "$TEST_ROOT/cgroup" && mount -t cgroup2 none "$TEST_ROOT/cgroup"` и затем запускать `runc-lite` с `--cgroup-root "$TEST_ROOT/cgroup"`.

## Шаги теста
1. Создай контейнер:
   ```bash
   CONTAINER_ID="manual-start-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CONTAINER_ID"
   ```
   Убедись, что `state.json` содержит статус `"created"`.
2. Запусти init-процесс:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" start "$CONTAINER_ID"
   sleep 0.2
   ```
3. Проверки:
   ```bash
   STATE_FILE="$RUNTIME_ROOT/state/$CONTAINER_ID/state.json"
   jq '.status' "$STATE_FILE"   # ожидаем "running"
   jq '.pid' "$STATE_FILE"      # ожидаем >0
   PID=$(jq -r '.pid' "$STATE_FILE")
   test -d "/proc/$PID" && echo "init process alive"
   ```
   Дополнительно можно выполнить `ps -p "$PID" -o pid,cmd`.
4. Убедись, что `delete` в активном состоянии не сработает (ожидаем ошибку):
   ```bash
   if "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" delete "$CONTAINER_ID"; then
       echo "ERROR: delete succeeded while running" && exit 1
   fi
   ```
5. Заверши контейнер:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" kill --signal KILL "$CONTAINER_ID"
   sleep 0.2
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" delete "$CONTAINER_ID"
   ```

## Очистка
```bash
if mountpoint -q "$TEST_ROOT/cgroup"; then
    umount "$TEST_ROOT/cgroup"
fi
rm -rf "$TEST_ROOT"
```

## Вывод
Фича считается реализованной, если после `start` состояние переходит в `running`, PID фиксируется в `state.json`, процесс существует в `/proc`, а команда `delete` блокируется до остановки контейнера.
