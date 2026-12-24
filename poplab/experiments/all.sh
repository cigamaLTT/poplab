#!/bin/sh
# Every experiment of one PoP, one after the other (about 6 hours).
set -e
cd "$(dirname "$0")"
./addserver.sh
./restart.sh
./hotload.sh
./points.sh
./admit.sh
