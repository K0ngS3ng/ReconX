#!/usr/bin/env bash
# Worker bootstrap script (placeholder)

set -euo pipefail

echo "Installing base packages (Ubuntu)"
sudo apt-get update -y
sudo apt-get install -y curl git unzip

echo "TODO: download and install alterx, goaltdns, gotator, massdns, puredns"

exit 0
