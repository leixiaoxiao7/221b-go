#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
make api
make config
# This directory is not its own git repo; the toplevel is the parent tree.
# Limit the diff to 221b-go so unrelated parent changes do not fail T0-02.
git diff --exit-code -- .
