#!/bin/sh
# Review of Step 5c.1: the dry run's signal test, many times, with a load of its own.
# Each process runs TestReleaseDryRunThatASignalEnds <count> times: six cases in each run, two shells and
# three signals. The processes are the load.
# usage: dry-run-under-load.sh <a copy of the tree> <a new work directory> <processes> <count>
# It writes only inside the work directory, and the tests' own temporary directories.
tree=$1
n=$3
count=$4
mkdir "$2" || exit 1
work=$(cd "$2" && pwd)
cd "$tree" || exit 1
go test -c -o "$work/tally.test" ./cmd/tally || exit 1
cd cmd/tally || exit 1
i=0
while [ "$i" -lt "$n" ]; do
  "$work/tally.test" -test.run 'TestReleaseDryRunThatASignalEnds' -test.count "$count" > "$work/$i.log" 2>&1 &
  i=$((i + 1))
done
wait
echo "cases that failed: $(cat "$work"/*.log | grep -c -- '    --- FAIL') of $((n * count * 6)); what was left:"
cat "$work"/*.log | grep -E "left \[" | sed -E 's/tally-release-dry-run\.[A-Za-z0-9]+/tally-release-dry-run.X/' | sort | uniq -c
