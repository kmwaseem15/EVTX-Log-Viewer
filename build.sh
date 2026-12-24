#!/usr/bin/env sh
# Copyright 2026 Khan Waseem
# SPDX-License-Identifier: Apache-2.0
# Cross-compiles the portable Windows EXE (works on Linux, macOS or Windows with Go 1.26+; use the version in go.mod for a byte-identical EXE).
set -e
cd "$(dirname "$0")"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o EVTX_Log_Viewer.exe .
echo "Built EVTX_Log_Viewer.exe"
