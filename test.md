# Feature 1 — Create Container

## Commands
- Feature action (invoked inside the automated test): ``./minioci create --bundle <bundle> <id>``
- Test execution: ``RUNC_LITE_BIN=./minioci tests/minimal/test_create_command.sh``

## Result
- Test outcome: **PASSED** — `runc-lite create` stores state.json with status `created`, records the rootfs path, and rejects duplicate IDs.
