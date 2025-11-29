# Manual Test 06 — PID, Mount, and UTS namespaces

Проверяем, что контейнер изолирован по PID, mount и UTS: свой PID 1, локальные монтирования и изолированное имя хоста.

## Подготовка
1. Переменные:
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-manual.XXXXXX)"
   export RUNTIME_ROOT="$TEST_ROOT/runtime"
   mkdir -p "$RUNTIME_ROOT"
   ```
2. Собери bundle с BusyBox и процессом `sleep 1000` (см. предыдущие тесты).
3. Обнови `config.json`, чтобы выдать контейнеру CAP_SYS_ADMIN (нужно для монтирования):
   ```bash
   python3 - "$TEST_ROOT/bundle/config.json" <<'PY'
import json, sys
cfg_path = sys.argv[1]
with open(cfg_path, 'r', encoding='utf-8') as fh:
    cfg = json.load(fh)
proc = cfg.setdefault('process', {})
caps = proc.setdefault('capabilities', {})
values = ['CAP_SYS_ADMIN']
for key in ('bounding','effective','inheritable','permitted','ambient'):
    caps[key] = values
with open(cfg_path, 'w', encoding='utf-8') as fh:
    json.dump(cfg, fh, indent=2)
PY
   ```

## Шаги
1. Создай и запусти контейнер:
   ```bash
   CID="manual-ns-$(date +%s)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" create --bundle "$TEST_ROOT/bundle" "$CID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" start "$CID"
   ```
2. Проверь PID namespace изнутри:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" \
       /bin/sh -c 'busybox ps -o pid,comm; test "$(busybox ps -o pid | busybox awk "NR==2")" -eq 1'
   ```
   Ожидание: первый процесс имеет PID 1, и таблица процессов содержит только задачи контейнера.
3. Mount namespace: внутри контейнера смонтируй tmpfs и убедись, что хост это не видит.
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" \
       /bin/sh -c 'mkdir -p /mnt && mount -t tmpfs tmpfs /mnt && busybox touch /mnt/marker && umount /mnt'
   ```
   На хосте проверь, что `mountpoint -q "$TEST_ROOT/bundle/rootfs/mnt"` возвращает ненулевой код и файл `mnt/marker` отсутствует.
4. UTS namespace: меняем hostname внутри контейнера и убеждаемся, что хост не затронут.
   ```bash
   OLD_HOST="$(hostname)"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" hostname container-test
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" exec "$CID" hostname
   hostname
   ```
   Последняя команда (на хосте) должна вывести исходный `OLD_HOST`.
5. Заверши контейнер:
   ```bash
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" kill --signal KILL "$CID"
   "$RUNC_LITE_BIN" --root "$RUNTIME_ROOT" delete "$CID"
   ```

## Очистка
```bash
rm -rf "$TEST_ROOT"
```

## Критерии успеха
- Внутри контейнера PID init равен 1, внешние процессы не видны.
- Монтирование tmpfs внутри контейнера не становится mountpoint на хосте.
- `hostname container-test` влияет только на контейнер.
