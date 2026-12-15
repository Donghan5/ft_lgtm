# IPFS 공개 접근 PoC 결과

> PoC code and logs were removed after the implementation landed (TS22, 2026-12-15). Paths below refer to
> `poc/ipfs-public/` at commit `31f011c`: `git show 31f011c:poc/ipfs-public/<file>`.

2026-12-10. 프로젝트 VM(VirtualBox NAT), 호스트는 휴대폰 핫스팟으로 보이는 망(IPv4 NAT), Kubo v0.43.2 기본 설정.
VM과 네트워크 설정은 바꾸지 않았다. 판정은 에이전트의 제안이며 `docs/validation.md`는 바꾸지 않았다.

## 1. 결론

이중 NAT 뒤에서도 공개 게이트웨이 한 곳(Pinata)에서는 같은 CID가 4/4회 열렸다. 단, 게이트웨이에 따라 실패한다.
`ipfs.io`는 확인하지 못했다(사람이 브라우저로 확인해야 함).
**학교 Wi-Fi에서는 실패했다(§2.1).** 위 성공은 휴대폰 핫스팟으로 보이는 망에서만 확인됐다.

## 2. 측정

main.c와 output.txt가 든 디렉터리를 매번 새로 만들어 올렸다.

| 게이트웨이 | 결과 |
|---|---|
| `gateway.pinata.cloud` | 4/4 성공. 파일 내용 일치, 디렉터리 목록 표시. 업로드 후 18~40 s |
| `ipfs.filebase.io` | 0/3, 120 s 동안 504 |
| `4everland.io` | 0/4, 120~300 s 동안 504 |
| `ipfs.io`, `dweb.link` | 자동 확인 불가. §3 |
| `w3s.link`, `nftstorage.link` | 자동 확인 불가 (첫 요청부터 429) |

- 공개 provider 기록(`delegated-ipfs.dev`)은 1~22 s 안에 등록됐다.
- AutoNAT 판정은 Private이다. 외부에서 직접 접속할 수 없고 relay 주소로만 알려진다.
- hole punching은 14회 중 7회 성공, 7회 실패했다. 성공한 경로는 모두 QUIC(UDP)이다.
- 504가 NAT 탓인지 그 게이트웨이 자체의 한계인지는 구분하지 못했다(공개 서버에 올린 대조군이 없음).

### 2.1 학교 Wi-Fi (2026-12-10 18:32~18:50 UTC, 호스트 10.80.x.x)

| 항목 | 결과 |
|---|---|
| hole punching | 0/11 성공 |
| Pinata에서 우리 파일 | 실패. Kubo 시작 약 15분 뒤 새로 올린 파일도 120 s 안에 안 열림 |
| Pinata에서 유명한 공개 CID (대조군) | 성공 (200, 5~7 s) |
| `trustless-gateway.link`에서 같은 공개 CID | 521/525/526. 우리 파일과 무관한 게이트웨이 쪽 오류 |
| 호스트의 공인 IPv6 | 없음 |
| 사람이 브라우저로 연 테스트 링크 | 502 Bad Gateway |

Pinata 대조군은 열리므로 우리 노드에 접속하지 못하는 것이 원인으로 보인다.
STUN으로 확인하니 VM을 거치지 않은 호스트에서도 목적지 4곳마다 외부 포트가 달랐다(symmetric NAT). UDP hole punching이 성립하기 어려운 조건이다.
학교에서는 핫스팟을 쓸 수 없다(사용자 확인). Wi-Fi를 바꾸는 방법은 평가 때 쓸 수 없다.

공용 게이트웨이 쪽으로 먼저 접속하는 방식(peering, 임시 설정, 시험 후 제거)도 시험했다.

| 대상 | 연결 | 새 파일 조회 |
|---|---|---|
| `bitswap.filebase.io` | 성공, 유지됨 | `ipfs.filebase.io` 0/2 |
| `bitswap.pinata.cloud` | 실패 (EOF) | `gateway.pinata.cloud` 0/2 |

502가 `ipfs.io` 쪽 장애인지 우리 파일에 접속하지 못해서인지는 구분하지 못했다.

## 3. ipfs.io의 변경

curl로 요청하면 첫 요청부터 429와 함께 "service worker gateway only로 전환" 안내를 준다(`Sunset: 2026-09-21`).
headless 브라우저에는 Cloudflare 사람 확인 화면이 떠서 중단했다. 검사를 우회하지 않았다.
따라서 `ipfs.io` 확인은 자동화할 수 없고, M2처럼 사람이 브라우저로 해야 한다.

## 4. 개선 후보 (미시험, 대체됨)

2026-12-10 사용자 지시로 외부 서버 안은 쓰지 않는다. 이후 시험은 `../ipfs-k8s/RESULTS.md`를 따른다.

| 방법 | 장점 | 단점 |
|---|---|---|
| A. 현재 NAT 유지, 평가 때 한계를 설명 | 변경 없음. 과제가 설명을 허용 | 게이트웨이에 따라 실패 |
| B. VM에 bridged 어댑터 추가 + IPv6 | VM이 공인 IPv6를 받으면 직접 접속될 수 있음 | `Vagrantfile` 변경. 망이 inbound IPv6를 허용해야 함 |
| C. 원격 서버를 relay 또는 peer로 사용 | 가장 안정적 | "클라우드 서비스 금지"와의 충돌을 확인해야 함 |

## 5. 재현

VM 안에서 `./setup.sh` 실행 후 `IPFS_PATH=~/ipfs-poc/repo ~/ipfs-poc/kubo/ipfs daemon`을 켜고 `./measure.sh`.
`ipfs.io` 브라우저 확인은 `BROWSER_TEST.md`를 따른다.
로그: `logs/baseline.log`(첫 측정. 게이트웨이 목록이 지금과 다름), `logs/repeat.log`, `logs/holepunch.log`.

## 6. 한계

Kubernetes 밖에서 실행했다. 네트워크 한 곳에서만 쟀다(집·학교 망은 다를 수 있음). 코드 리뷰는 받지 않았다.
