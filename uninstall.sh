#!/usr/bin/env bash
# Uninstall bluemang. Removes only the binary.
set -eu

BIN="bluemang"
removed=0

for dir in "$HOME/.local/bin" "/usr/local/bin" "/usr/bin"; do
  if [ -f "$dir/$BIN" ]; then
    if rm -f "$dir/$BIN" 2>/dev/null; then
      echo "Removed $dir/$BIN"
      removed=1
    else
      echo "Could not remove $dir/$BIN (try sudo)" >&2
    fi
  fi
done

if [ "$removed" -eq 0 ]; then
  echo "$BIN is not installed in the usual places."
fi
