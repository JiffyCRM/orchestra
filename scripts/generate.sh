#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v protoc >/dev/null 2>&1; then
  echo "protoc is required but was not found in PATH" >&2
  exit 1
fi

GOBIN="${GOBIN:-$(go env GOPATH)/bin}"
export PATH="$GOBIN:$PATH"

PROTOC_GEN_GO_VERSION="v1.36.6"
PROTOC_GEN_GO_GRPC_VERSION="v1.5.1"

go install "google.golang.org/protobuf/cmd/protoc-gen-go@${PROTOC_GEN_GO_VERSION}"
go install "google.golang.org/grpc/cmd/protoc-gen-go-grpc@${PROTOC_GEN_GO_GRPC_VERSION}"

# user.proto, membership.proto, and entity.proto under api/proto are vendored
# copies of the domain protos (go_package rewritten to this module) so the
# Docker build stays self-contained in this directory. Keep them in sync with
# ../user/api/proto/user/v1/user.proto,
# ../membership/api/proto/membership/v1/membership.proto, and
# ../entity/api/proto/entity/v1/entity.proto.
protoc \
  -I api/proto \
  --go_out=. \
  --go_opt=module=github.com/JiffyCRM/orchestra \
  --go-grpc_out=. \
  --go-grpc_opt=module=github.com/JiffyCRM/orchestra \
  api/proto/orchestra/v1/orchestra.proto \
  api/proto/user/v1/user.proto \
  api/proto/membership/v1/membership.proto \
  api/proto/entity/v1/entity.proto

echo "generated api/orchestra/v1, api/user/v1, api/membership/v1 and api/entity/v1"
