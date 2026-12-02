#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 1 ]; then
  echo "Usage: $0 <matrix-os>"
  exit 1
fi

os=$1

# This fork authenticates only through Git Credential Manager and ignores GH_TOKEN. CI runners have no GCM
# credential, so the API calls these tests make cannot authenticate there. Skip them in this fork's CI; they still run
# locally and in upstream cli/cli.
if [ -n "${GITHUB_ACTIONS:-}" ] && [ "${GITHUB_REPOSITORY:-cli/cli}" != "cli/cli" ]; then
  echo "Skipping \"gh attestation\" integration tests in ${GITHUB_REPOSITORY}: credentials come only from Git Credential Manager, which has no credential on CI runners."
  exit 0
fi

# Get the root directory of the repository
rootDir="$(git rev-parse --show-toplevel)"

verify_test_dir="$rootDir/test/integration/attestation-cmd/verify"
echo "Running all \"gh attestation verify\" tests"
for script in "$verify_test_dir"/*.sh; do
  if [ -f "$script" ]; then
    echo "Running $script..."
    bash "$script"
  fi
done

download_test_dir="$rootDir/test/integration/attestation-cmd/download"
echo "Running all \"gh attestation download\" tests"
for script in "$download_test_dir"/*.sh; do
  if [ -f "$script" ]; then
    echo "Running $script..."
    bash "$script" "$os"
  fi
done
