#!/bin/sh
# Every multi-PoP experiment, one after the other (about 6 hours).
set -e
cd "$(dirname "$0")"
./select.sh
./bgptimers.sh
./ttl.sh
