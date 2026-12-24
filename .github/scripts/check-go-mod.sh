#!/bin/sh
# SPDX-FileCopyrightText: 2020-2026 João Pinheiro
# SPDX-License-Identifier: Apache-2.0
#
# Fails when the go.mod of a module needs an update. The workspace (go.work) hides this from the build and the tests,
# but the SBOM workflow, which runs without it after the merge, fails.
export GOWORK=off

failed=0
for mod in go.mod provider/*/go.mod; do
	dir=$(dirname "$mod")
	if ! (cd "$dir" && go list -mod=readonly -m all >/dev/null); then
		echo "$mod is not up to date: run 'make tidy-all'"
		failed=1
	fi
done
exit $failed
