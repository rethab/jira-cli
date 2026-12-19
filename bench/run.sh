#!/usr/bin/env bash
set -euo pipefail
PLATFORMS=linux/amd64,linux/arm64,linux/arm/v6,linux/arm/v7
REG=127.0.0.1:5000/jira-cli
lscpu | grep -E 'Model name|^CPU\(s\)'

build() {
  local name=$1 file=$2 builder=$3 t0 t1
  t0=$(date +%s.%N)
  docker buildx build --builder "$builder" --progress plain --platform "$PLATFORMS" \
    --provenance mode=max --build-arg VERSION=main -f "$file" -t "$REG:$name" --push . \
    > "log-$name-$RUN.txt" 2>&1 || { tail -30 "log-$name-$RUN.txt"; exit 1; }
  t1=$(date +%s.%N)
  echo "BENCH run=$RUN variant=$name build=$(echo "$t1 - $t0" | bc)"
}

fresh_container_builder() {
  docker buildx rm bench >/dev/null 2>&1 || true
  local t0 t1
  t0=$(date +%s.%N)
  docker buildx create --name bench --driver docker-container --driver-opt network=host --bootstrap >/dev/null 2>&1
  t1=$(date +%s.%N)
  echo "SETUP run=$RUN driver=docker-container create+bootstrap=$(echo "$t1 - $t0" | bc)"
}

for RUN in 1 2; do
  for v in $VARIANTS; do
    case $v in
      dockerdriver)
        docker buildx prune -af --builder default >/dev/null
        docker image prune -af >/dev/null
        build "$v" bench/Dockerfile.base default
        ;;
      *)
        fresh_container_builder
        build "$v" "bench/Dockerfile.$v" bench
        ;;
    esac
  done
done

for v in $VARIANTS; do
  for p in ${PLATFORMS//,/ }; do
    id=$(docker create --platform "$p" "$REG:$v")
    docker cp "$id:/bin/jira" jira.bin
    docker rm "$id" >/dev/null
    echo "BIN variant=$v $p $(sha256sum jira.bin | cut -d' ' -f1)"
  done
  docker run --rm --platform linux/amd64 "$REG:$v" -c 'jira version'
done
