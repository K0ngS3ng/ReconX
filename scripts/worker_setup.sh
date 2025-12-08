#!/usr/bin/env bash
# Worker bootstrap script (updated requirements)

set -euo pipefail

LOG=/root/worker_setup.log
exec > >(tee -a "$LOG") 2>&1

echo "[reconx] starting worker bootstrap"

############################################################
# 1. Install base packages
############################################################
echo "[reconx] updating apt and installing base packages"

apt-get update -y
apt-get install -y curl git unzip build-essential ca-certificates make gcc

############################################################
# 2. Install Go (official binary - Go 1.25.5)
############################################################
GO_VERSION="1.25.5"

echo "[reconx] installing Go ${GO_VERSION}"

rm -rf /usr/local/go
curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" -o /tmp/go.tar.gz
tar -C /usr/local -xzf /tmp/go.tar.gz
rm -f /tmp/go.tar.gz

############################################################
# 3. Configure Go environment
############################################################
echo "[reconx] configuring Go environment"

export GOROOT=/usr/local/go
export GOPATH=/root/go
export PATH=$GOROOT/bin:$GOPATH/bin:/usr/bin:/bin

mkdir -p "$GOPATH/bin"

# Persist environment for future shells
cat >> ~/.bash_profile <<EOF
export GOROOT=/usr/local/go
export GOPATH=/root/go
export PATH=/usr/local/go/bin:\$GOPATH/bin:\$PATH
EOF

source ~/.bash_profile || true

############################################################
# 4. Install massdns
############################################################
if [ ! -x /usr/local/bin/massdns ]; then
    echo "[reconx] installing massdns"
    rm -rf /tmp/massdns || true
    git clone https://github.com/blechschmidt/massdns.git /tmp/massdns
    (cd /tmp/massdns && make)
    install -m 0755 /tmp/massdns/bin/massdns /usr/local/bin/massdns
fi

############################################################
# 5. Install ProjectDiscovery & related tools
############################################################
echo "[reconx] installing puredns + subfinder"

# New puredns repository path
go install github.com/d3mondev/puredns/v2@latest || true

# subfinder remains same
go install github.com/projectdiscovery/subfinder/v2/cmd/subfinder@latest || true

############################################################
# 6. Summary
############################################################
echo "[reconx] installation complete"
echo "[reconx] go version: $(go version || true)"
echo "[reconx] puredns: $(command -v puredns || echo 'not installed')"
echo "[reconx] subfinder: $(command -v subfinder || echo 'not installed')"
echo "[reconx] massdns: $(command -v massdns || echo 'not installed')"

exit 0
