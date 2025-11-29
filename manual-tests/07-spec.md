# Manual Test 07 — `spec` command

Цель: проверить, что `runc-lite spec` создаёт валидный OCI bundle (config.json + rootfs).

## Шаги
1. Подготовка каталога:
   ```bash
   export RUNC_LITE_BIN=${RUNC_LITE_BIN:-./minioci}
   export TEST_ROOT="$(mktemp -d /tmp/runc-lite-spec.XXXXXX)"
   cd "$TEST_ROOT"
   ```
2. Запусти команду:
   ```bash
   "$RUNC_LITE_BIN" spec --bundle .
   ```
3. Проверка содержимого:
   - Появились `config.json` и каталог `rootfs/` (пустой).
   - `config.json` читается и содержит ключи `ociVersion`, `process`, `root`, `linux.namespaces`.
     ```bash
     python3 - <<'PY'
import json, sys
with open('config.json', 'r', encoding='utf-8') as fh:
    cfg = json.load(fh)
assert cfg['ociVersion']
assert cfg['process']['args'], 'process.args empty'
assert cfg['root']['path'] == 'rootfs'
assert len(cfg['linux']['namespaces']) > 0
print('config looks OK')
PY
     ```
4. Быстрая проверка «работоспособности» конфига:
   - Добавь простой busybox rootfs и запусти контейнер:
     ```bash
     cp $(command -v busybox) rootfs/busybox
     (cd rootfs && ln -sf busybox sh)
     "$RUNC_LITE_BIN" run --bundle "$TEST_ROOT" test-spec
     "..." # ожидается сообщение об отсутствии `/bin/sh` → отредактируй config или добавь `bin` каталог
     ```
   - Чтобы реально запустить, поправь `config.json` (process.args → `/busybox sh`) и повтори create/start.

## Очистка
```bash
rm -rf "$TEST_ROOT"
```

## Проверки
- Файл config.json создаётся и проходит базовую валидацию скриптом выше.
- Минимальный rootfs появляется, дальнейшая работоспособность зависит от наполнения rootfs.
