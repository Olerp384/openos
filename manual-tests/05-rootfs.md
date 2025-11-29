# Manual Test 05 — Rootfs isolation, /proc, and /dev

Цель: подтвердить, что контейнер запускается внутри chroot-окружения, где смонтирован собственный `/proc` и доступны базовые устройства `/dev/null`/`/dev/zero`.

## Подготовка
1. Экспортируй переменные и подготовь bundle (аналогично предыдущим тестам):
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   mkdir -p "$TEST_ROOT/bundle/rootfs/bin"
   cp "$(command -v busybox)" "$TEST_ROOT/bundle/rootfs/bin/busybox"
   (cd "$TEST_ROOT/bundle/rootfs/bin" && ln -sf busybox sh)
   mkdir -p "$TEST_ROOT/bundle/rootfs"/{proc,sys,tmp,dev,result}
   cat >"$TEST_ROOT/bundle/config.json" <<'JSON'
   {
     "ociVersion": "1.0.2",
     "process": {
       "args": ["/bin/sh", "-c", "sleep 1000"],
       "env": ["PATH=/bin:/sbin:/usr/bin:/usr/sbin"],
       "cwd": "/",
       "user": {"uid": 0, "gid": 0, "additionalGids": [0]}
     },
     "root": {"path": "rootfs", "readonly": false},
     "linux": {
       "namespaces": [
         {"type": "mount"}, {"type": "pid"}, {"type": "network"},
         {"type": "ipc"}, {"type": "uts"}, {"type": "cgroup"}
       ]
     }
   }
   JSON
   ```
2. (Опционально) смонтируй выделенный `cgroup2` и используй `--cgroup-root`.
3. Создай файл-маркер на хосте, который не должен быть виден внутри контейнера:
   ```bash
   HOST_MARKER="$TEST_ROOT/host-marker"
   echo "secret" > "$HOST_MARKER"
   ```

## Шаги
1. Создай и запусти контейнер:
   ```bash
   CID="manual-rootfs-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" start "$CID"
   ```
2. Проверка `/proc`:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" \
       /bin/sh -c 'cat /proc/self/mountinfo | busybox grep " /proc "'
   ```
   Ожидаем строку вида `- proc proc` — это подтверждает, что procfs смонтирован внутри контейнера.
3. Проверка `/dev` устройств:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" \
       /bin/sh -c 'ls -l /dev/null; busybox dd if=/dev/zero of=/result/zero bs=1 count=1 status=none'
   ```
   Убедись, что `/dev/null` отображается как символьное устройство (`1,3`), а `dd` завершается без ошибок.
4. Проверка chroot изоляции (маркер недоступен):
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" \
       /bin/sh -c "if [ -e '$HOST_MARKER' ]; then exit 1; fi"
   ```
   Команда должна завершиться с кодом `0`, подтверждая, что абсолютный путь из хоста недоступен внутри контейнера.
5. Очистка контейнера:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" kill --signal KILL "$CID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" delete "$CID"
   ```

## Очистка окружения
```bash
if mountpoint -q "$TEST_ROOT/cgroup"; then
    umount "$TEST_ROOT/cgroup"
fi
rm -rf "$TEST_ROOT"
```

## Критерии успешности
- `mountinfo` содержит точку монтирования `/proc` (тип `proc`).
- `/dev/null` существует и работает; запись в `/dev/zero` возможна.
- Абсолютный путь к файлу на хосте недоступен внутри контейнера.
