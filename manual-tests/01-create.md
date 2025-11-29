# Manual Test 01 — `create` command

Проверяем минимальные обязанности `runc-lite create`: создание состояния контейнера и подготовку rootfs.

## Подготовка окружения
1. Убедись, что бинарь `runc-lite` (или `minioci`) доступен: `which runc-lite` или укажи путь через переменную `RUNC_LITE_BIN`.
2. Экспортируй удобные переменные:
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   ```
3. Создай OCI bundle:
   ```bash
   mkdir -p "$TEST_ROOT/bundle/rootfs/bin"
   cp "$(command -v busybox)" "$TEST_ROOT/bundle/rootfs/bin/busybox"
   (cd "$TEST_ROOT/bundle/rootfs/bin" && ln -sf busybox sh)
   mkdir -p "$TEST_ROOT/bundle/rootfs"/{proc,sys,tmp,dev}
   cat >"$TEST_ROOT/bundle/config.json" <<'JSON'
   {
     "ociVersion": "1.0.2",
     "process": {
       "args": ["/bin/sh", "-c", "sleep 1"],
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

## Шаги теста
1. Выполни `create` с отдельным runtime root:
   ```bash
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   CONTAINER_ID="manual-create-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CONTAINER_ID"
   ```
2. Проверь, что создан `state.json`:
   ```bash
   STATE_FILE="$RUNTIME_ROOT/state/$CONTAINER_ID/state.json"
   test -f "$STATE_FILE" && echo "state exists"
   jq '.status' "$STATE_FILE"
   jq '.rootfsPath' "$STATE_FILE"
   ```
   Ожидания:
   - статус `"created"`
   - `rootfsPath` указывает на `.../bundle/rootfs`
3. Убедись, что повторный `create` с тем же ID падает:
   ```bash
   if "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CONTAINER_ID"; then
       echo "ERROR: duplicate create succeeded" && exit 1
   fi
   ```

## Очистка
```bash
"$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" delete "$CONTAINER_ID" 2>/dev/null || true
rm -rf "$TEST_ROOT"
```

## Вывод
Тест считается пройденным, если `state.json` появится со статусом `created`, поле `rootfsPath` корректно, а повторный `create` завершается ошибкой.
