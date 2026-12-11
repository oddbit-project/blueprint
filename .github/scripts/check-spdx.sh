#!/bin/sh
# SPDX-FileCopyrightText: 2020-2026 João Pinheiro
# SPDX-License-Identifier: Apache-2.0

# Fails when a tracked Go, shell or Python file has no SPDX-License-Identifier
# in its first 8 lines.
missing=$(git ls-files '*.go' '*.sh' '*.py' | while IFS= read -r f; do
	head -n 8 "$f" | grep -q 'SPDX-License-Identifier:' || echo "$f"
done)
if [ -n "$missing" ]; then
	echo "Missing SPDX header (see an existing file for the format):"
	echo "$missing"
	exit 1
fi
