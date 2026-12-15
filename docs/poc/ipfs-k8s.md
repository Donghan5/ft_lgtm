# Kubernetes 위 IPFS PoC 결과

> PoC code and logs were removed after the implementation landed (TS22, 2026-12-15). Paths below refer to
> `poc/ipfs-k8s/` at commit `31f011c`: `git show 31f011c:poc/ipfs-k8s/<file>`.

2026-12-10, 학교 Wi-Fi. VM 안의 k3s v1.37.3+k3s1, Kubo v0.43.2. 클라우드나 외부 서버를 쓰지 않는다.
판정은 에이전트의 제안이며 `docs/validation.md`와 스펙 상태는 바꾸지 않았다. 코드 리뷰는 받지 않았다.

## 1. 결론

VM 안의 요구사항은 동작한다. 공용 게이트웨이는 학교 Wi-Fi에서도 `ipfs.orbitor.dev`로 열린다. 새로 켠 직후 안 열리던 문제는 peering과 relay 대기로 해결했다(§3.2).

| PDF 요구사항 | 결과 |
|---|---|
| 로컬 Kubernetes에서 실행 (IV.0.2) | 통과 |
| 코드와 출력을 한 디렉터리로 업로드, CID 발급 (V.1.4) | 통과. 백엔드 대신 테스트 Pod가 RPC로 업로드 |
| `ipfs.lgtm.local/ipfs/<CID>` (IV.0.2, V.1.4) | 통과. 호스트에서 `curl --resolve`로도 확인 |
| 같은 CID가 공용 게이트웨이에서 열림 (V.1.4) | `ipfs.orbitor.dev`에서 통과. 휴대폰에서도 열림(사용자 확인, 휴대폰의 망은 기록 안 됨) |
| NAT 한계를 평가자에게 설명 (V.1.4) | §3의 근거 사용 |

## 2. 보안 확인

- Kubo는 비루트(uid 1000), 읽기 전용 루트, capability 전부 제거, `RuntimeDefault` seccomp로 동작한다.
- k3s의 네트워크 정책이 실제로 적용된다. 다른 Pod의 RPC 접속은 거부되고, 같은 Pod에 `app=backend` 라벨을 붙이면 허용되며, 라벨을 되돌리면 다시 거부된다.
- RPC는 `ipfs.lgtm.local`로 노출되지 않는다(404).
- Pod를 재시작해도 파일이 유지된다(PVC).

## 3. 공용 게이트웨이

### 3.1 되는 곳과 안 되는 곳

학교 NAT는 UDP와 TCP 모두 symmetric이고 UPnP·NAT-PMP·PCP 응답과 공인 IPv6가 없다. 외부에서 먼저 들어올 수 없다.
게이트웨이의 노드에 우리가 되걸 수 있으면 열린다. 게이트웨이를 하나씩 시험하며 hole punch 로그로 확인했다.

| 게이트웨이 | 공개 CID(대조군) | 우리 파일 | 되걸기 |
|---|---|---|---|
| `ipfs.orbitor.dev` (지역 주소 3개 포함) | 200 | 성공, 반복 5/5 | 성공 |
| `gateway.pinata.cloud` | 200 | 실패 | 실패 |
| `ipfs.filebase.io`, `4everland.io` | 200 | 실패 | 확인 못 함. 먼저 연결해 둬도 filebase는 실패 |
| `ipfs.cyou`, `dget.top`, `ipfs.storry.tv` | 실패 | - | 판단 불가 |
| `ipfs.io`, `dweb.link` | - | - | 학교 망에서는 안 된다고 본다. §3.4 |

### 3.2 새로 켠 직후 (`cold_start.sh`, `logs/cold-start.log`)

| 조건 | 성공 | 첫 성공까지 |
|---|---|---|
| A. 켜자마자 업로드 | 0/3 | 100 s 안에 안 열림 |
| B. relay 주소가 생긴 뒤(33~59 s) 업로드 | 3/3 | 33~65 s, 그다음 파일은 1 s |
| C. orbitor 노드에 미리 연결(임시 peering) 후 업로드 | 3/3 | 33 s |

사용자 승인(2026-12-10)에 따라 B와 C를 함께 적용했다(`ipfs.yaml`의 `ipfs-init`, `wait_relay.sh`).
Pod 재시작을 3회 반복했고(`logs/test.log`), 재시작 직후 올린 파일은 32~61 s, relay 준비 후 올린 파일은 1~2 s에 열렸다.

### 3.3 리뷰어 의견 (codex, agy, Herdr 읽기 전용)

둘 다 첫 진단의 J1(원인)과 J2(orbitor로 충족)에 동의하지 않았다. 게이트웨이와 실패 노드를 연결짓지 않았고 cold start를 시험하지 않았다는 지적을 받아 §3.1, §3.2를 추가로 쟀다.

### 3.4 ipfs.io 제한 (2026-12-10 사용자가 인지하고 수용)

**학교 Wi-Fi에서는 `ipfs.io`로 열 수 없다고 본다.** 공용 접근은 `ipfs.orbitor.dev`로 증명한다.

- 2026-08-25 공지로 `ipfs.io`는 서버가 파일을 대신 가져오지 않고, 브라우저의 service worker가 노드에 직접 접속하는 방식이 됐다.
- service worker gateway 문서에 따르면 예비로 쓰던 공용 trustless 게이트웨이는 폐지됐고, NAT 뒤의 노드는 UPnP나 포트 개방이 필요하다. 실제로 `trustless-gateway.link`는 유명한 공개 CID에도 계속 52x를 낸다.
- 학교 망에서는 UPnP 응답이 없고 우리가 포트를 열 수 없다. 여는 사람의 브라우저에는 peering으로 미리 연결해 둘 수 없다.
- 되게 하려면 외부에서 접속할 수 있는 망이나 원격 서버가 필요하다. 핫스팟은 학교에서 안 되고 원격 서버는 쓰지 않기로 했다.
- 확인한 범위: 위 문서와 측정으로 판단했다. 사용자가 처음 본 502의 원인을 브라우저에서 직접 추적하지는 않았다.

평가 때 설명: "`ipfs.io`는 중앙 서버가 파일을 대신 가져오던 방식을 2026년에 중단했습니다. 이제 브라우저가 제 노드에 직접 접속해야 하는데 학교 NAT가 막습니다. 그래서 직접 가져오는 방식이 남아 있는 `orbitor`에서 같은 CID를 보여 드립니다."

근거:
- 과제 PDF 11쪽(공용 게이트웨이 요구), 12쪽(NAT 한계 설명, `ipfs.io` 시험 안내)
- https://blog.ipfs.tech/2026-08-beyond-sponsored-gateways/
- https://github.com/ipfs/service-worker-gateway (README)

## 4. 재현

VM 안에서 실행한다. 결과는 `logs/test.log`.

```sh
cd /vagrant/poc/ipfs-k8s
./setup.sh
./deploy.sh
./test.sh
```

제거: `sudo k3s-uninstall.sh`. `poc/ipfs-public/browser_test.sh`는 같은 4001 포트를 쓰므로 함께 실행하지 않는다.

## 5. 한계

- 이 PoC의 hostPort 4001과 Traefik은 시험용 선택이다. 스펙의 D 항목은 정하지 않았다.
- VM 재부팅과 새 VM에서의 설치는 시험하지 않았다.
- 시험용 curl Pod(`backend`, `stranger`)에는 처음 실행 때 K1 보안 설정이 없었다. 2026-12-11 사용자 결정에 따라 `clients.yaml`에 K1을 넣었고(`backend`는 업로드 파일을 쓰므로 `/tmp` emptyDir 1Mi 추가),
  다시 실행했다(`logs/test.log` 마지막 실행): 13개 모두 통과, 두 Pod 모두 UID 100에 읽기 전용 루트. 판정은 그대로다.
  IPFS 노드에는 처음부터 K1이 적용되어 있었다. 오래 떠 있던 Kubo Pod는 배포 시점에 relay 주소가 없었고, 시험 중 재시작한 뒤 10 s 만에 생겼다.
