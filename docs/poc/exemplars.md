# O4 exemplar PoC 결과

> PoC code and logs were removed after the implementation landed (TS22, 2026-12-15). Paths below refer to
> `poc/exemplars/` at commit `31f011c`: `git show 31f011c:poc/exemplars/<file>`.

2026-12-11. VM 안의 k3s에서 실행. 사용자 승인으로 스펙의 O4를 C로 바꿨다(`docs/specifications/observability.md`). `docs/validation.md`는 사람이 기록한다.

## 1. 결론

**가능하다.** 그래프의 점에서 trace, trace에서 로그까지 설계한 경로 그대로 이어진다.

Go SDK → Collector (OTLP) → Mimir (remote write) · Tempo · Loki → Grafana

| PDF 요구사항 (V.2.3) | 결과 |
|---|---|
| 그래프의 점을 누르면 해당 trace가 열림 | 통과. 점 → "Query with Tempo" 두 번 클릭 |
| "Logs for this span"이 관련 로그를 보여 줌 | 통과. Grafana 13.4.0에서는 버튼 이름이 "Related logs" |
| trace에 오류 표시 | 통과. 실패한 span과 root span에 오류 상태 |

확인 방법: `test.sh`로 데이터 경로를, headless Chrome으로 실제 클릭을 확인했다. 화면은 `logs/screens/`.

## 2. 본 개발에 반영할 것

- **한 번만 실행했을 때**: 점은 나오지만 p95 선과 세로축이 비었다. 새로 생긴 카운터는 첫 값만으로 `rate()`를 계산할 수 없다.
  `rate` 결과가 없으면 누적값을 쓰도록 쿼리를 바꿔 해결했다. 대신 요청이 없는 동안에는 누적 p95가 표시된다.
- **세로축**: 범위를 정하지 않으면 범위를 벗어난 느린 점이 맨 위에 눌려 찍힌다. 0~5 s로 시작하게 했다.
- **점 개수**: 요청마다 점이 생기지 않는다. 수십 번 요청해도 일부만 점으로 남는다(SDK가 구간별로 표본을 남기고 Grafana도 솎아 냄).
- **히스토그램 구간**: p95 선은 구간 경계로 추정한 값이라 실제와 다르다. 정확한 값은 점과 trace를 본다.
- Collector의 `batch` processor는 0.167.0에서 deprecated 경고가 나온다.

## 3. 자원

LGTM과 IPFS를 모두 켠 상태에서 VM 메모리 약 2.0 GB 사용(전체 12 GB). 부하가 거의 없는 짧은 측정이다.

## 4. 재현

VM 안에서 실행한다.

```sh
cd /vagrant/poc/exemplars
./deploy.sh
./test.sh
```

제거: `sudo k3s kubectl delete namespace o4-poc`

## 5. 한계

- 앱은 실제 컴파일과 실행 대신 시간만 흉내 낸다.
- 저장소가 모두 emptyDir라 Pod를 재시작하면 데이터가 사라진다.
- 재실행(§6)에서는 데이터 경로만 확인했다. headless Chrome 클릭은 다시 하지 않았다.
- p95 패널 하나만 만들었다. PDF는 모든 지속 시간 그래프에서 점 클릭을 요구한다.

## 6. G2 보완 재실행 (2026-12-11)

처음 실행 때 `app`(backend 역할)에 K1 보안 설정이 없었고 N1–N3 네트워크 정책도 없었다. TS22(G2) 위반이다.
사용자 결정(2026-12-11)에 따라 매니페스트를 고쳐 다시 실행했다.

- `app`: K1 적용(UID 10050, `readOnlyRootFilesystem`, `capabilities.drop: [ALL]`, `seccompProfile: RuntimeDefault`).
- N1: namespace 기본 ingress 차단. Traefik → `app`, `grafana`만 허용.
- N2: `app`의 egress는 Collector(4317)와 DNS만.
- N3: Mimir·Loki·Tempo는 Collector(쓰기)와 Grafana(조회)만, Collector는 `app`의 OTLP만 받는다.
- 정책이 실제로 막는지 보려고 K1을 적용한 `probe` Pod를 두었다.

결과(`logs/test.log` 두 번째 실행): 데이터 경로 11개, 정책 검사 14개, Traefik → Grafana 허용 1개, UID 확인 1개 모두 통과.
N2는 정책이 없는 Traefik을 대조군으로 확인했다(`probe`는 연결되고 `app`은 거부). N3이 막는 대상으로는 N2를 따로 증명할 수 없기 때문이다.
N2를 빼면 이 검사가 실패하는지는 확인하지 않았다(정책을 푸는 것이 G2 위반).
정책을 걸어도 O4 판정은 그대로다. 차단된 연결은 연결 거부(curl 종료 코드 7)로 끝나며, 서비스가 꺼져도 같은 코드가 나오므로 `test.sh`는 대상 Pod가 Ready인지 먼저 확인한다.
