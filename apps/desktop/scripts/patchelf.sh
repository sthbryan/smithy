#!/bin/sh
# linuxdeploy's patchelf ($PATCHELF) for the AppImage. It sets a library path in every program it finds, and that breaks
# rg, which is static and position independent. The programs in cli/ load no library, so they are left as they are.
case "$*" in */cli/*) exit 0 ;; esac
own=$(dirname "$(readlink "/proc/$PPID/exe")")/patchelf
[ -x "$own" ] || own=patchelf
exec "$own" "$@"
