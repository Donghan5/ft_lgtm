k="sudo k3s kubectl -n ipfs-poc"; i="$k exec deploy/ipfs -- ipfs"; N=12D3KooWJ4n4UXup2uKPptckUN8twsHxh1NAu2ahqSjzZkGmkHRb
up() { c=; while [ -z "$c" ]; do n=$(od -An -N8 -tx8 /dev/urandom|tr -d ' '); c=$($k exec backend -- sh -c "echo 'int main(void){return 0;}'>/tmp/main.c; echo 'hello $n'>/tmp/output.txt; curl -s --max-time 10 -F 'file=@/tmp/main.c;filename=run%2Fmain.c' -F 'file=@/tmp/output.txt;filename=run%2Foutput.txt' 'http://ipfs-rpc:5001/api/v0/add?cid-version=1'" 2>/dev/null| sed -n 's/.*"Name":"run","Hash":"\([^"]*\)".*/\1/p'); [ -z "$c" ] && sleep 2; done; }
try() { b=$SECONDS; st=; while ((SECONDS-b<100)); do o=$(curl -sSL -w ' %{http_code}' --max-time 35 https://ipfs.orbitor.dev/ipfs/$c/output.txt 2>&1); grep -q "hello $n" <<<"$o" && { st="OK after $((SECONDS-b))s"; break; }; sleep 3; done; echo "[$1] $(date +%T) $c ${st:-FAIL $(tail -c 40 <<<$o)} relays=$($i id -f '<addrs>'|grep -c p2p-circuit) connected=$($i swarm peers|grep -c $N)"; }
cold() { $k delete pod -l app=ipfs --wait=true >/dev/null; $k rollout status deploy/ipfs --timeout=120s >/dev/null; sleep 3; }
relay() { b=$SECONDS; until (( $($i id -f '<addrs>'|grep -c p2p-circuit) > 0 )) || ((SECONDS-b>120)); do sleep 2; done; echo "   relay ready after $((SECONDS-b))s"; }
for r in 1 2 3; do
 cold; up; try "A$r immediate"; 
 cold; relay; up; try "B$r after-relay"; up; try "B$r second-upload"
 cold; $i swarm peering add /ip4/185.191.117.102/tcp/4001/p2p/$N /ip4/185.191.117.102/udp/4001/quic-v1/p2p/$N >/dev/null; sleep 5; up; try "C$r peering"
done
echo DONE
