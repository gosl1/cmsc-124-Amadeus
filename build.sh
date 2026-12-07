#!/usr/bin/env bash
set -e

# Create bin output directory
mkdir -p bin

# main.go now lives in the repo root, so build the root package (".")
go build -o bin/interpreter .
