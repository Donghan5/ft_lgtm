# O4 exemplar PoC 결과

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
- 네트워크 정책(N1–N3)은 적용하지 않았다.
- p95 패널 하나만 만들었다. PDF는 모든 지속 시간 그래프에서 점 클릭을 요구한다.
