# Manual Test 03 — `delete` command

Проверяем, что `runc-lite delete` удаляет состояние и cgroup только после остановки контейнера.

## Подготовка окружения
1. Подготовь бинарь/переменные, как в предыдущих тестах:
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   ```
2. (Опционально) Смонтируй отдельный `cgroup2` и используй его для теста:
   ```bash
   mkdir -p "$TEST_ROOT/cgroup"
   mount -t cgroup2 none "$TEST_ROOT/cgroup"
   export CGROOT="$TEST_ROOT/cgroup"
   ```
   Если не монтируешь, используй системный `/sys/fs/cgroup`.
3. Создай OCI bundle с BusyBox (см. тесты 01–02) — тот же `config.json` подходит.

## Шаги теста
1. Создай и запусти контейнер:
   ```bash
   CONTAINER_ID="manual-delete-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" --cgroup-root "${CGROOT:-/sys/fs/cgroup}" \
       create --bundle "$TEST_ROOT/bundle" "$CONTAINER_ID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" --cgroup-root "${CGROOT:-/sys/fs/cgroup}" \
       start "$CONTAINER_ID"
   sleep 0.2
   ```
2. Проверь, что `state.json` существует и статус `"running"`. Зафиксируй путь к cgroup:
   ```bash
   STATE_DIR="$RUNTIME_ROOT/state/$CONTAINER_ID"
   STATE_FILE="$STATE_DIR/state.json"
   jq '.status' "$STATE_FILE"    # ожидаем "running"
   CGROUP_PATH="${CGROOT:-/sys/fs/cgroup}/$CONTAINER_ID"
   test -d "$CGROUP_PATH" && echo "cgroup exists"
   ```
3. Убедись, что `delete` пока не работает:
   ```bash
   if "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" --cgroup-root "${CGROOT:-/sys/fs/cgroup}" \
        delete "$CONTAINER_ID"; then
       echo "ERROR: delete succeeded while running" && exit 1
   fi
   ```
4. Останови контейнер и дождись статуса `stopped`:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" --cgroup-root "${CGROOT:-/sys/fs/cgroup}" \
       kill --signal KILL "$CONTAINER_ID"
   sleep 0.2
   jq '.status' "$STATE_FILE"   # ожидаем "stopped"
   ```
5. Теперь удали контейнер:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" --cgroup-root "${CGROOT:-/sys/fs/cgroup}" \
       delete "$CONTAINER_ID"
   ```
6. Проверки после удаления:
   ```bash
   test ! -e "$STATE_DIR" && echo "state removed"
   test ! -d "$CGROUP_PATH" && echo "cgroup removed"
   ```

## Очистка
```bash
if mountpoint -q "$TEST_ROOT/cgroup"; then
    umount "$TEST_ROOT/cgroup"
fi
rm -rf "$TEST_ROOT"
```

## Вывод
Фича выполнена, если `delete` отклоняется до остановки контейнера, а после `kill` полностью удаляет `state.json` и соответствующий cgroup.
