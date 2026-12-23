#!/usr/bin/env bash
set -euo pipefail

yq=$1
tmp=$(mktemp -d)
trap 'rm -f "$tmp/kubectl" "$tmp/created" "$tmp/missing-output"; rmdir "$tmp"' EXIT
cp local/test/kubectl "$tmp/kubectl"
chmod +x "$tmp/kubectl"
export PATH="$tmp:$PATH"
export MOCK_CREATED_FILE="$tmp/created"

make -s -o yq minikube-install-eventing YQ="$yq"
[[ -f "$MOCK_CREATED_FILE" ]]
rm -f "$MOCK_CREATED_FILE"
if MOCK_BAD_AUTH=1 make -s -o yq minikube-install-eventing YQ="$yq" >"$tmp/missing-output" 2>&1; then
  echo 'Missing client password was accepted' >&2
  exit 1
fi
[[ ! -f "$MOCK_CREATED_FILE" ]]
echo 'Missing client password correctly rejected.'
