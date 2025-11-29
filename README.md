# minioci

## 1. Краткое описание
minioci — минималистичный OCI-совместимый runtime на Go, предназначенный для локальных экспериментов с контейнерами. Он использует только примитивы ядра Linux и не зависит от runc, Docker или других реализаций, сохраняя при этом совместимость с OCI bundle.

## 2. Поддерживаемые возможности
- Команды `create`, `start`, `run`, `state`, `kill`, `delete` реализуют базовый жизненный цикл контейнера.
- Rootless-режим через user namespaces; требуется настроить `/etc/subuid`/`/etc/subgid` и делегированное поддерево cgroup v2. В этом режиме недоступны устройства и потребуются современные ядра.
- Используются namespaces (PID, NET, IPC, UTS, CGROUP, USER, MOUNT), cgroups v2 для CPU/memory/pids, seccomp-фильтр allowlist, подготовка SELinux-меток (пока заглушки).
- Опционально создаётся transient systemd scope (system или user mode); при отсутствии systemd механизм отключается автоматически.

## 3. Архитектура
- CLI (`cmd/minioci`) парсит флаги и вызывает `RuntimeImpl`.
- `internal/runtime` управляет состоянием контейнеров, загрузкой OCI-конфига, подготовкой subsystems.
- `internal/oci` — типы и загрузка `config.json`.
- `internal/ns`, `internal/cgroups`, `internal/seccomp`, `internal/selinux`, `internal/systemd`, `internal/state`, `internal/log` — подсистемы для namespaces, cgroup v2, seccomp, SELinux, systemd, хранения состояния и логирования.

## 4. Установка
Требования: Go 1.22+, ядро Linux 5.8+ с user namespaces, cgroup v2, seccomp, SELinux (при необходимости), systemd 241+ (для scope). Проект предполагает локальный запуск в уже имеющемся каталоге исходников.

Сборка:
```bash
go build ./cmd/minioci
```

## 5. Быстрый старт
1. Подготовьте rootfs (например, распакуйте busybox в `bundle/rootfs`).
2. Создайте `bundle/config.json` с полями `process`, `root`, `linux` (namespaces, uid/gid mappings, ресурсы).
3. Выполните команды:
   ```bash
   minioci create --bundle ./bundle <id>
   minioci start <id>
   minioci run --bundle ./bundle <id>
   minioci state <id>
   minioci kill --signal TERM <id>
   minioci delete <id>
   ```
   Доступны флаги `--root`, `--cgroup-root`, `--rootless`, `--systemd-scope`, `--systemd-user`, `--systemd-unit`.

## 6. Безопасность
Комбинация namespaces, chroot/pivot_root, ограничений cgroup v2 и seccomp обеспечивают изоляцию процесса. SELinux пока реализован в виде заглушки. Ограничения: нет управления устройствами и AppArmor, pivot_root упрощён. Рекомендуется использовать новые ядра, минимальные профили seccomp, отдельного пользователя и доверенное rootfs.

## 7. План развития
- Добавление команд exec/pause/resume, хуков OCI, checkpoint/restore.
- Расширение поддержки mounts, устройств, SELinux/AppArmor, улучшение seccomp.
- Полноценный DBus-клиент systemd и интеграции с CRI/CNI/shim для pod-ориентированных сценариев.
