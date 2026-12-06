#!/usr/bin/env bash
set -euo pipefail

if [ $# -ne 1 ]; then
  echo "Usage: $0 <version>  (ex: $0 0.5.3)"
  exit 1
fi

NEW_VER="${1#v}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

python3 - "$ROOT" "$NEW_VER" << 'PY'
import json, re, sys

root, ver = sys.argv[1], sys.argv[2]

# 1. web/package.json
p_pkg = f"{root}/web/package.json"
with open(p_pkg, "r") as f:
    pkg = json.load(f)
pkg["version"] = ver
with open(p_pkg, "w") as f:
    json.dump(pkg, f, indent=2)
    f.write("\n")

# 2. desktop/src-tauri/tauri.conf.json
p_tauri = f"{root}/desktop/src-tauri/tauri.conf.json"
with open(p_tauri, "r") as f:
    tc = json.load(f)
tc["version"] = ver
with open(p_tauri, "w") as f:
    json.dump(tc, f, indent=2)
    f.write("\n")

# 3. desktop/src-tauri/Cargo.toml
p_cargo = f"{root}/desktop/src-tauri/Cargo.toml"
with open(p_cargo, "r") as f:
    cargo = f.read()
cargo_new, n = re.subn(r'^version\s*=\s*"[^"]+"', f'version = "{ver}"', cargo, count=1, flags=re.M)
assert n == 1, "❌ Champ version introuvable dans Cargo.toml"
with open(p_cargo, "w") as f:
    f.write(cargo_new)

print(f"✅ Version mise à jour vers {ver} dans web/package.json, tauri.conf.json et Cargo.toml")
PY
