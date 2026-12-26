#!/usr/bin/env bash
# Usage: handoff/setup.sh <work directory>. Gets the sources again. Nothing goes into the repository.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
mkdir -p "$1/src" "$1/an" "$1/py" "$1/slicers"
S=$(cd "$1" && pwd)
cp "$here"/an/* "$S/an/"; cp "$here"/py/* "$S/py/"; cp -r "$here/model" "$S/"
cd "$S/src"
fetch() { mkdir "$1"; git -C "$1" init -q; git -C "$1" remote add origin "$2"; git -C "$1" sparse-checkout set --no-cone "${@:4}"; git -C "$1" fetch -q --depth 1 --filter=blob:none origin "$3"; git -C "$1" checkout -q FETCH_HEAD; }
fetch orca https://github.com/OrcaSlicer/OrcaSlicer.git 47622d3810dc1e2e501e58e681f415eb8087f363 /scripts/ /resources/profiles/ /resources/printers/ /resources/info/ /src/libslic3r/ /docs/ /AGENTS.md &
fetch prusa https://github.com/prusa3d/PrusaSlicer.git e45e1e9d08781ef3aac1bfaed6af4be1e14b23fb /resources/presets/prusa-research-fff/ /src/slic3r-shared/ /specs/presets/ &
fetch ps298src https://github.com/prusa3d/PrusaSlicer.git refs/tags/version_2.9.8 /src/libslic3r/ &
fetch settings-fff https://github.com/prusa3d/PrusaSlicer-settings-prusa-fff.git c2fb1ad2f3af1c7eccdf10fd8906434690d2e250 '/*' &
fetch settings-nonprusa https://github.com/prusa3d/PrusaSlicer-settings-non-prusa-fff.git a01e756eceadc4d7b47e56f7296f00e4dd6b85bf '/*' &
fetch pr18478 https://github.com/OrcaSlicer/OrcaSlicer.git refs/pull/18478/head /resources/profiles/Prusa/ /resources/profiles/Prusa.json &
wait
