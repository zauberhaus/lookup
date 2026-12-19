#!/usr/bin/env bash
# Build everything (including the examples) and run all tests with coverage.
#
# Usage: tests.sh [-q]
#   -q, --quiet  don't print the test output as plain text, only the summary
#                of gotestfmt
set -euo pipefail
cd "$(dirname "$0")"

quiet=false
for arg in "$@"; do
	case "$arg" in
	-q | --quiet) quiet=true ;;
	-h | --help)
		sed -n '2,6s/^# \{0,1\}//p' "$0"
		exit 0
		;;
	*)
		echo "unknown option: $arg (see $0 --help)" >&2
		exit 2
		;;
	esac
done

# report the result at the end, also when a step fails and set -e stops the script
finish() {
	local status=$?
	if [ "$status" -eq 0 ]; then
		printf '\n\033[32mSUCCESS: build, vet and tests passed\033[0m\n'
	else
		printf '\n\033[31mFAIL: exit status %d\033[0m\n' "$status"
	fi
}
trap finish EXIT

# the examples are programs without tests, make sure they still compile
go build ./...
go vet ./...

run_tests() {
	go test -race -json -coverprofile=coverage.txt -v $(go list ./... | grep -Ev '/(mock|examples|node_modules)(/|$)' || true) 2>&1
}

if $quiet; then
	run_tests | go tool gotestfmt
else
	# the test output as plain text (as go test -v prints it, from the JSON
	# events; other lines, such as build errors, as they are), then the
	# summary of gotestfmt. fd 4 is the script's stdout.
	plain='. as $line | try (fromjson | if .Action == "output" then .Output else empty end) catch ($line + "\n")'
	{
		{ run_tests | tee /dev/fd/3 | go tool gotestfmt >&4; } 3>&1 | jq -Rrj --unbuffered "$plain"
	} 4>&1
fi

# generated mocks are not part of the coverage
grep -v '_mock\.go:' coverage.txt > coverage.tmp && mv coverage.tmp coverage.txt

go tool cover -func=coverage.txt
