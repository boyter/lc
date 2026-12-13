#!/usr/bin/env bash
#
# Rebuilds the licence data lc carries, from the SPDX release in
# assets/database (fetched and recorded by scripts/fetch_spdx.sh). Run it
# from the repository root.
#
# It stops at the first failure, so nothing half built is left behind:
#
#  1. assets/database writes licence_database.json and
#     internal/detect/spdx_ids.go, the licence and exception id lists;
#  2. go generate runs scripts/include.go, which copies the database into
#     the internal/detect package, where internal/detect/licence_data.go
#     embeds it;
#  3. every test runs, so a change in the data is seen at once.

set -euo pipefail

echo "building the database..."
go run ./assets/database

echo "copying the database into the detect package..."
go generate ./...

echo "running all tests to see how it went..."
go test ./...
