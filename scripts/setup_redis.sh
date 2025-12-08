#!/usr/bin/env bash
# Install and start Redis server if not present. If Redis is already installed and running,
# this script will leave it as-is.

set -euo pipefail

LOG=/root/setup_redis.log
exec > >(tee -a "$LOG") 2>&1

echo "[reconx] setup_redis.sh starting"

REDIS_BIN=$(command -v redis-server || true)
if [ -n "$REDIS_BIN" ]; then
  echo "[reconx] redis-server found at $REDIS_BIN"
  if command -v systemctl >/dev/null 2>&1; then
    if systemctl is-active --quiet redis-server; then
      echo "[reconx] redis-server service is already active"
      exit 0
    else
      echo "[reconx] redis-server installed but not active; attempting to start"
      systemctl enable --now redis-server || true
      if systemctl is-active --quiet redis-server; then
        echo "[reconx] redis-server started"
        exit 0
      else
        echo "[reconx] failed to start redis-server via systemd"
      fi
    fi
  else
    echo "[reconx] systemctl not found; assuming redis is usable"
    exit 0
  fi
fi

echo "[reconx] installing redis-server via apt"
apt-get update -y
DEBIAN_FRONTEND=noninteractive apt-get install -y redis-server

if [ -f /etc/redis/redis.conf ]; then
  # Optionally allow remote connections if REDIS_BIND_ALL is set
  if [ "${REDIS_BIND_ALL:-false}" = "true" ]; then
    echo "[reconx] configuring redis to bind 0.0.0.0 (REDIS_BIND_ALL=true)"
    sed -i "s/^bind .*/bind 0.0.0.0/" /etc/redis/redis.conf || true
    # disable protected mode if exposing to network (user is responsible for firewall)
    sed -i "s/^protected-mode .*/protected-mode no/" /etc/redis/redis.conf || true
  fi
fi

if command -v systemctl >/dev/null 2>&1; then
  systemctl enable --now redis-server || true
  sleep 1
  if systemctl is-active --quiet redis-server; then
    echo "[reconx] redis-server installed and running"
    exit 0
  else
    echo "[reconx] redis-server installation completed but service not active"
    exit 2
  fi
else
  echo "[reconx] systemctl not available; attempting to start redis-server directly"
  # try to start redis-server in background
  if command -v redis-server >/dev/null 2>&1; then
    redis-server /etc/redis/redis.conf &
    sleep 1
    if pgrep -x redis-server >/dev/null 2>&1; then
      echo "[reconx] redis-server started (direct)"
      exit 0
    else
      echo "[reconx] failed to start redis-server"
      exit 3
    fi
  fi
fi
