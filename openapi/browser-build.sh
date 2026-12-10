#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
repo=$(dirname "$root")
NPM=${NPM:-npm}

# The committed npm lockfile is required for reproducible plugin builds.
if [ ! -f "$root/package-lock.json" ]; then
  echo "OpenAPI: missing dependency lockfile; run npm install --prefix openapi --package-lock-only and review it before building" >&2
  exit 1
fi
"$NPM" ci --prefix "$root" --ignore-scripts --no-audit --no-fund

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

# Use Scalar's published classic standalone bundle: no runtime ESM/CDN imports are permitted.
node - "$root" "$work/scalar.js" <<'JS'
const fs = require('node:fs');
const path = require('node:path');
const [root, output] = process.argv.slice(2);
const directory = path.join(root, 'node_modules', '@scalar', 'api-reference');
const manifest = JSON.parse(fs.readFileSync(path.join(directory, 'package.json'), 'utf8'));
const expected = JSON.parse(fs.readFileSync(path.join(root, 'package.json'), 'utf8')).dependencies['@scalar/api-reference'];
if (manifest.version !== expected) throw new Error('Unexpected Scalar version');
if (typeof manifest.browser !== 'string') throw new Error('Scalar classic browser bundle not found');
const bundle = path.resolve(directory, manifest.browser);
if (!bundle.startsWith(directory + path.sep) || !bundle.endsWith('.js')) throw new Error('Invalid Scalar browser bundle path');
fs.copyFileSync(bundle, output);
JS

"$repo/node_modules/.bin/tsc" "$root/browser.ts" --target ES2022 --lib ES2022,DOM,DOM.Iterable --strict --outDir "$work"
{
  cat "$root/storage.js"
  printf '\n;\n'
  cat "$work/scalar.js"
  printf '\n;\n'
  cat "$work/browser.js"
} > "$work/plugin.js"
# Respect the existing SDK per-asset limit; do not enlarge the plugin sandbox or package format.
[ "$(wc -c < "$work/plugin.js" | tr -d ' ')" -le 8388608 ] || { echo 'Scalar exceeds the plugin asset limit' >&2; exit 1; }
mkdir -p "$root/assets"
# Preserve the published bundle's notices and include all installed dependency license files.
node "$root/licenses.mjs" "$root/node_modules" "$work/THIRD_PARTY_LICENSES.txt"
mv "$work/plugin.js" "$root/assets/plugin.js"
mv "$work/THIRD_PARTY_LICENSES.txt" "$root/assets/THIRD_PARTY_LICENSES.txt"
