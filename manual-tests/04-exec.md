# Manual Test 04 — `exec` command

Проверяем, что `runc-lite exec <id> <cmd>` выполняет дополнительный процесс внутри уже запущенного контейнера.

## Подготовка окружения
1. Требуются утилиты `nsenter` и `chroot` (обычно входят в util-linux). Проверка: `which nsenter`, `which chroot`.
2. Подготовь переменные и временные директории (как в тестах 01–03):
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   ```
3. (Опционально) смонтируй отдельный `cgroup2` и укажи его через `--cgroup-root`.
4. Собери bundle с BusyBox и `sleep 1000` как процесс по умолчанию (см. предыдущие инструкции).

## Шаги теста
1. Создай и запусти контейнер:
   ```bash
   CONTAINER_ID="manual-exec-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CONTAINER_ID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" start "$CONTAINER_ID"
   sleep 0.2
   ```
2. Выполни дополнительную команду внутри контейнера (создадим маркер в rootfs):
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CONTAINER_ID" \
       /bin/sh -c "echo exec-run > /exec-marker.txt"
   ```
3. Проверки:
   - Файл `"$TEST_ROOT/bundle/rootfs/exec-marker.txt"` существует и содержит строку `exec-run`.
   - `state.json` по-прежнему сообщает статус `"running"` (контейнер не перезапускается).
4. Изучить вывод `nsenter`/`minioci` на наличие ошибок — их быть не должно.
5. Очисти контейнер:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" kill --signal KILL "$CONTAINER_ID"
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
Тест считается пройденным, если `runc-lite exec` создает ожидаемый побочный эффект внутри rootfs и не меняет состояние контейнера (остается `running`).
