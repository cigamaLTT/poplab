#!/bin/sh
# Three ways to run the CDN, after what large CDNs publish about theirs:
#   cloudflare  anycast,               files stored on their 2nd request
#   cloudfront  DNS nearest, TTL 60 s, files stored on their 1st request
#   akamai      DNS with load, TTL 20 s, files stored on their 2nd request
# 60-150 s: Hanoi's users send 10 times more; 210 s: the Hanoi PoP loses power.
. "$(dirname "$0")/world-lib.sh"
export KEEPALIVE=3 HOLD=9
for run in 1 2 3 4 5; do
  for style in cloudflare cloudfront akamai; do
    grep -qs "^$style run-$run " results/styles/summary.txt && continue # already measured
    case $style in
      cloudflare) export MODE=anycast TTL=60 ADMIT=2 ;;
      cloudfront) export MODE=nearest TTL=60 ADMIT=1 ;;
      akamai) export MODE=load TTL=20 ADMIT=2 ;;
    esac
    measure "styles/$style/run-$run" 330 "sleep 60; mark; hot 90 & sleep 150; mark; poweroff hanoi"
    start=$(at 1) hot=$(at 2) off=$(at 3)
    echo "$style run-$run" \
      "normal: $(result -from $start -to $hot)" \
      "hot: $(result -from $hot -to $((hot + 90)) -users hanoi,hanoi-hot,bangkok)" \
      "poweroff: $(result -from $off -dead hanoi -users hanoi,bangkok)" | save
  done
done
