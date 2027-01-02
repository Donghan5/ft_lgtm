# Wasmtime Go 바인딩 PoC 결과 (A8, A9, A10, R4)

> PoC code and logs were removed after the implementation landed (TS22, 2027-01-02). Paths below refer to
> `poc/wasmtime-go/` at commit `3121322`: `git show 3121322:poc/wasmtime-go/<file>`.

2026-12-10. 프로젝트 VM(6 CPU, Linux 6.8), Go 1.27.5, `wasmtime-go` v51.0.0 + Wasmtime 51.0.1 라이브러리(§6), wasi-sdk 34.0.
판정은 에이전트의 제안이다. A8, A9, A10은 사람이 승인해 `application.md`에 기록했고(A8·A9는 2026-12-11), R4는 `rules/clean-code.md`에 반영했다(2026-12-11).
`docs/validation.md`는 사람이 기록한다.

## 1. 요약

| 항목 | 제안 판정 | 결론 |
|---|---|---|
| A8 10 kB 출력 제한 | 가능 | `fd_write`를 Go 함수로 대체하면 쓰는 도중 정확히 10240 B에서 끊긴다 |
| A9 epoch 중단 | 가능, 조건부 | 허용된 import와 A8 방식만 쓰면 5.0~5.1 s에 끊긴다. 블로킹 host call은 끊지 못한다 |
| A10 초기화 5 s 제한 | 가능 (자식 프로세스) | 같은 프로세스에서는 끊을 수 없다. 요청마다 자식 프로세스를 쓰기로 결정했다(2026-12-10). §4.1 참고 |
| R4 명시적 `Close` | 가능, 예외 있음 | 주요 객체는 모두 `Close`가 있다. 일부 보조 객체는 finalizer에만 의존한다 |

**보안:** `wasmtime-go` v51.0.0에 포함된 Wasmtime에는 critical 취약점 2건이 있다. 이 PoC는 수정된 51.0.1을 링크하도록
고쳤다. §6 참고.

## 2. A8 출력 제한

| 방식 | 결과 |
|---|---|
| `Linker.AllowShadowing` + Go `fd_write` | 채택 제안. 정확히 10240 B 통과, 1 B 초과 시 trap. stdout + stderr 공유. 8 MB 한 번에 쓰기도 10240 B만 저장 |
| `SetStdoutFile` 일반 파일 | 부적합. 1 s 동안 75 MB 기록 |
| `SetStdoutFile` FIFO | 부적합. 파이프가 차면 guest가 host call에서 멈추고 epoch로 끊기지 않음 |
| C API `wasi_config_set_stdout_custom` | 헤더에는 있으나 Go 바인딩이 노출하지 않음 (실험 안 함) |

시간 초과나 trap 전에 출력된 줄은 보존된다. 차이점: guest가 `close(1)` 한 뒤에도 쓰기가 성공한다(영향 작음).
10 kB를 10240 B로 해석했다. 명세에는 10000인지 10240인지 없다.

## 3. A9 실행 시간

공유 engine 하나, 10 ms ticker, 5 s 기한으로 측정했다.

- 무한 루프, `sched_yield`, stdin 읽기, 빈 쓰기, 생성자, start section: 4.99~5.00 s.
- 호출 하나가 무거운 경우: 8 MB `random_get` 5.11 s, 벡터 100만 개 `fd_write` 5.01 s.
- 동시 12개(CPU 6개): 4.99~5.00 s. 그동안 다른 프로그램은 0.3 ms에 정상 완료.
- 스택 오버플로, 0 나누기, 범위 밖 접근, `abort` 후에도 Go 프로세스는 정상.
- FIFO에 막힌 host call: 기한 1 s인데 4 s 후에도 멈춘 채였다.

현재 import 허용 목록과 A8 방식을 유지하는 한 별도 watchdog은 필요 없다고 본다. 한계: 실행 중인 store 하나만 일찍 끊는 방법이
없어서(epoch는 engine 공용) 클라이언트가 연결을 끊어도 기한까지 돈다.

### 3.1 재검증 (2026-12-11)

코드: `a9_child_test.go`. 로그: `logs/a9.log`. Wasmtime 51.0.1, 확정된 구조(요청별 자식 프로세스, `RLIMIT_DATA` 256 MB)에서 실행했다.
과제 PDF V.1.3의 요구는 "Time limit (e.g., 5 seconds)"이다. 값이 예시라서 5 s는 요구를 만족한다.

| 확인한 것 | 결과 |
|---|---|
| I1 허용 import 14개를 한 번씩 호출 (인자 변형 포함 21가지) | 멈추는 호출 없음. 가장 느린 것은 10 MB `random_get` 약 0.21 s |
| 같은 21가지를 무한 반복 | 모두 시간 초과로 종료. 최대 5.08 s |
| 기존 무한 루프 9종 + start section | 모두 시간 초과로 종료. 최대 5.1 s 이내 |
| 무거운 호출 3종을 각각 동시 12개 (CPU 6개) | 36개 모두 종료, 최대 5.21 s. 그동안 `hello`는 60 ms 안에 정상 완료 |
| 자식이 응답하지 않을 때 | 부모가 기한 + 1 s에 강제 종료 |

이 결과는 시험한 인자와 stdin을 물려주지 않는 설정에 한한다(이때 stdin 읽기는 바로 EOF가 된다). 허용 import마다 시험이 있는지,
호출 결과(errno)가 예상과 같은지, 동시 실행이 실제로 겹쳤는지도 검사한다. C 예제의 import는 A2의 `imports.py`로 확인했다(모두 허용 목록 안).

마지막 항목이 외부 watchdog 역할을 하므로 별도 장치는 필요 없다.
§3의 FIFO 시험은 A8 방식을 벗어나므로 다시 실행하지 않았다. backend 컨테이너 안에서는 확인하지 않았다.

## 4. A10 초기화 시간

`NewModule`은 취소할 수 없는 C 호출이다. 작은 소스로도 5 s를 넘길 수 있다 (inline asm `.rept`).

| 소스 | clang | wasm | Wasmtime (speed) | 메모리 |
|---|---|---|---|---|
| 270 B | 0.47 s | 160 kB | **7.13 s** | 70 MB |
| 271 B | 3.7 s | 1.4 MB | **60 s 초과** | 548 MB |
| 271 B | 14.5 s | 5.6 MB | **60 s 초과** | **2043 MB** |
| 230 B | 14.1 s | 4.9 MB | 25.8 s | 1979 MB |

최적화를 꺼도(`OptLevelNone`) 1.4 MB 예제는 60 s를 넘는다. 소스 크기 제한으로는 막을 수 없다.

| 대책 | 결과 |
|---|---|
| goroutine을 5 s 뒤 버림 | 부적합. 계속 CPU와 메모리를 쓴다 (7 s 예제에서 CPU 2.1 s 추가 소모) |
| 별도 프로세스 + 프로세스 그룹 kill | 5.05 s에 종료. 정상 프로그램 비용 +6.7 ms (6.6 → 13.2 ms) |
| 별도 프로세스에서 컴파일 + 실행 | `hello`가 전체 15 ms에 정상 완료 |
| 컴파일만 하는 자식 + `RLIMIT_AS` | 2 GB에서 `hello` 통과(1.5 GB는 실패), 메모리 폭주 예제는 그 자식만 abort |
| 컴파일 + 실행하는 자식 + `RLIMIT_AS` | **8 GB 필요** (6 GB는 실패). Wasmtime이 가상 주소를 크게 예약하기 때문으로 보인다. Go 바인딩은 예약 크기 설정을 노출하지 않아 사실상 쓸 수 없다 |

메모리 부족은 Rust `abort`로 이어지므로, 같은 프로세스에서 컴파일하면 요청 하나로 backend 전체가 죽을 수 있다.
`NewModuleDeserialize`는 입력을 신뢰하므로, 결과를 backend로 넘기기보다 실행까지 같은 자식에서 하는 편이 안전하다.

### 4.1 자식 프로세스 방식 (결정 2026-12-10)

코드: `parent.go`(부모), `child.go`(자식), `child_test.go`. 로그: `logs/child.log`.

부모가 자기 실행 파일을 `wasm-child`로 다시 실행하고 wasm을 stdin으로 넘긴다. 자식은 stdout으로 "초기화 완료"와 "실행 완료 + 결과"를
JSON으로 보고한다. 실행 5 s와 출력 제한은 자식 안에서 A8, A9 방식 그대로 지킨다.

| 확인한 것 | 결과 |
|---|---|
| 결과 일치 | fixture 18개에서 같은 프로세스 실행과 결과가 같음 |
| 비용 | `hello` 전체 16 ms (중앙값) |
| 초기화 제한 | 1 s로 설정 시 1.01 s에 종료 (`ErrInitTimeout`) |
| 요청 취소 | 실행 중에도 즉시 종료. A9의 "일찍 끊을 수 없음" 한계가 사라짐 |
| 메모리 상한 `RLIMIT_DATA` | 256 MB에서 정상 예제 통과, 2 GB를 쓰던 예제는 RSS 약 100 MB 이하에서 자식만 종료 |
| 동시 공격 6개 | 그동안 `hello`는 40 ms 이하에 정상 완료 |
| 이상한 자식 | 쓰레기 출력, 무한 출력, 단계 누락, 잘못된 결과, 멈춤, 결과 보고 후 비정상 종료 등 10가지 모두 오류 처리. 좀비 프로세스 없음 |

- `RLIMIT_AS`와 달리 `RLIMIT_DATA`는 예약만 한 가상 주소를 세지 않는다. `hello`는 192 MB부터 통과, 128 MB는 실패했다.
  너무 낮으면 초기화 실패가 `refused`(guest 자원 제한)로 잘못 분류될 수 있어 여유가 필요하다.
- 상한에 걸리는 큰 모듈도 있다. 720 kB 인공 예제는 256 MB에서 실패하고 1 GB에서 통과했다.
- trace: 부모가 두 보고의 도착 시각으로 초기화와 실행 시간을 잰다. 자식에 OpenTelemetry는 필요 없다.
- 부모의 환경 변수는 전달하지 않는다. `RLIMIT_CORE=0`만으로는 VM에서 코어 덤프가 막히지 않아 `PR_SET_DUMPABLE=0`을 쓴다.
- instantiation은 실행 시간으로 잰다(결정 2026-12-10, `application.md` §6.1에 반영).
  instantiation이 guest의 start section을 실행해서 둘을 나눌 수 없고, 사용자 코드의 무한 루프가 내부 오류로 분류되면 안 되기 때문이다.
- 자식은 하위 프로세스를 만들지 않으므로 프로세스 그룹 대신 Go 기본 kill을 쓴다(PID 재사용에 안전).
- 미확인: backend 컨테이너(K1 설정) 안에서의 동작, 부모가 비정상 종료할 때의 자식 정리(컨테이너의 PID 1이면 커널이 함께 종료한다).

## 5. R4 Close

| 측정 (1000회당, native 메모리 근사치) | 증가 |
|---|---|
| 공유 engine, GC 켬 | 0.3 MB 이하 |
| 공유 engine, GC 끔 | 대체로 0.6 MB 이하, 일부 라운드 최대 2.2 MB |
| 실행마다 새 engine, GC 켬 | 0 ~ +3.4 MB, 라운드별로 들쭉날쭉. 누수 여부 불명확 |
| 실행마다 새 engine, GC 끔 | +5.2 ~ +5.7 MB |
| 대조군: `Module.Close` 생략, GC 끔 | +41 ~ +47 MB |
| `Module.Imports()`, GC 끔 | 최대 +4 MB |

- backend 프로세스 안에서 실행한다면 engine과 linker는 하나를 공유하는 것이 좋다. 자식 프로세스 방식이면 종료할 때 OS가 회수한다.
- `Module.Imports()` 목록과 `FuncType`은 finalizer에만 의존한다. import 검사를 바인딩으로 하면 R4에 예외가 필요하다.
- `Close` 중복 호출은 안전하고, 닫힌 뒤 사용하면 panic 이다.

### 5.1 재검증 (2026-12-11)

코드: `r4_child_test.go`. 로그: `logs/r4.log`. 확정된 구조(요청별 자식 프로세스)에서 실행했다.

| 확인한 것 | 결과 |
|---|---|
| 부모가 자식 1650번 실행(준비 라운드 330번 제외. 정상 종료, trap, 출력 초과, 실행 거부, 요청 취소 포함) | 첫 라운드 대비 native 메모리 +0.5 MB 이하(계속 늘지 않음), fd 7개와 goroutine 2개로 변화 없음, 좀비 없음 |
| §5의 같은 프로세스 시험을 51.0.1에서 재실행 | 같은 경향. `Module.Close`를 생략하면 1000회당 +40 ~ +50 MB |
| 바인딩 소스 | engine, linker, store, module, trap, error는 `Close`가 있다. **instance는 `Close`가 없고** store를 닫을 때 해제된다. `Module.Imports()` 목록 전체는 finalizer로만 해제된다 |

이 시험은 요청마다 자원이 쌓이지 않는다는 것만 확인한다. 부모가 Wasmtime 객체를 만들지 않고 자식이 `Close`를 부른다는 규칙(R4) 자체는 코드 리뷰로 확인한다.

이 PoC에서 부모(`parent.go`)는 Wasmtime 객체를 만들지 않고, 자식의 것은 종료할 때 OS가 모두 회수한다. import 검사도 module 컴파일이 필요하므로 자식에서 해야 한다.

## 6. 보안: 패치된 Wasmtime 51.0.1로 고정

- GHSA-wpp4-fx5c-2pjv, GHSA-grwg-pjfq-cww7 (모두 critical): Cranelift 오컴파일로 guest 코드가 샌드박스를 벗어날 수 있음.
  임의의 wasm을 컴파일하는 이 프로젝트에 해당한다. 매우 큰 함수나 모듈이 필요하며, 공식 권고는 코드 크기 제한을 믿을 수 없다고 한다.
- 수정 버전은 Wasmtime 51.0.1 (2026-12-04)이지만, Go 프록시 기준 `wasmtime-go`의 최신은 아직 v51.0.0이다.
- OSV에 Go 패키지로는 등록되어 있지 않다(조회 결과 없음). `govulncheck`가 놓칠 가능성이 높다(직접 실행은 안 함).

조치:

| 장치 | 동작 |
|---|---|
| `setup.sh` | 바인딩 v51.0.0 사본에서 `libwasmtime.a`를 모두 빼고, 체크섬으로 고정한 공식 51.0.1만 넣는다 |
| `go.mod`의 `replace` | 그 사본만 사용한다. 사본이 없으면 빌드가 실패한다 (확인함) |
| `TestPatchedRuntimeIsLinked` | 바이너리에 링크된 버전을 검사한다. 51.0.0을 일부러 링크하면 실패한다 (확인함). `run.sh`에서 가장 먼저 실행된다 |

한계: 공식 지원 조합이 아니다(헤더 차이는 버전 번호뿐). 취약점을 직접 재현해서 막힌 것을 확인하지는 않았다.
linux/amd64 전용이다. backend 이미지를 만들 때 같은 조치가 필요하다. 바인딩이 51.0.1 이상으로 나오면 제거한다.

## 7. 결정이 필요한 것

| # | 결정 | 추천 |
|---|---|---|
| 1 | 패치 안 된 바인딩 처리 | PoC는 수정 완료(사람의 지시, 2026-12-10). 제품 backend에도 같은 방식 적용 |
| 2 | 컴파일과 실행의 위치 | **결정됨**(2026-12-10): 요청마다 자식 프로세스. `RLIMIT_DATA` 256 MB (§4.1) |
| 3 | A8을 `fd_write` 대체 방식으로 확정 | 확정 |
| 4 | 10 kB = 10240 B | 10240 B |
| 5 | R4 예외 (import 목록 finalizer) | **결정됨**(2026-12-11): 자식 종료로 해소 (§5.1) |

## 8. 재현

VM 안에서 (`vagrant ssh`):

```sh
cd /vagrant/poc/wasmtime-go
./setup-wasi-sdk.sh
./setup.sh
./run.sh
```

`setup-wasi-sdk.sh`가 wasi-sdk 34.0을 `~/a2`에 설치한다(2026-12-15, A2 PoC 삭제로 옮김). `run.sh`는 15분쯤 걸린다.
원본 로그: `logs/full.log` (51.0.1로 실행한 전체와 race 검사). 모든 테스트 통과, data race 없음.
§2~§5의 수치는 교체 전 51.0.0에서 측정했다.

## 9. 한계와 리뷰

- 도달 수준: 격리된 PoC. backend 컨테이너와 Kubernetes 안에서는 확인하지 않았다.
- R4의 native 메모리는 RSS에서 Go 런타임 몫을 뺀 근사치다.
- Gemini 리뷰 1회: `safe to ship: no` (확인한 것: high 4, med 4, nit 2). 모두 반영했다. 수정 후 재리뷰는 하지 않았다.
- Codex 리뷰: 실행 실패. 시작할 때 업데이트 확인 창에서 막혔고, 규칙(막힌 리뷰어에 응답하지 않음)에 따라 중단했다.
- 51.0.1 교체 리뷰 2회: Gemini `safe to ship: yes` (nit 1). Codex `safe to ship: no` (med 2, 보류): race 바이너리의 사전 버전 검사
  (같은 `go.mod`를 쓰므로 링크 대상이 같음), `run.sh`가 인자를 무시함(문서화된 사용법에 인자 없음).
- 자식 프로세스 리뷰 2회: Codex 1회차 high 2, med 3 / 2회차 high 1, med 1. Gemini 1회차 med 3, nit 1. start section 건을 빼고 모두 반영했다.
  두 리뷰어의 마지막 판정은 `safe to ship: no`이고, 마지막 수정(kill 방식, 종료 타이머)은 2회 제한 때문에 재리뷰하지 않았다.
- A9·R4 재검증 리뷰(2026-12-11): Codex 2회, 둘 다 `safe to ship: no`(1회차 high 3·med 3, 2회차 high 1·med 3). Gemini는 실행하지 않았다.
  - 반영: errno 확인, 실행 겹침 확인, 취소 오류 종류 확인, A9 문구 축소, 제한 밖에서 module을 컴파일하던 검사 제거. 마지막 수정은 2회 제한 때문에 재리뷰하지 않았다.
  - 반박: R4의 소유권 규칙은 시험이 아니라 코드 리뷰로 확인한다(2회차에서 Codex도 동의).
  - 보류: import가 실제로 호출됐는지의 증명과 I1 목록 중복(med). PoC 예제를 일부러 고쳐야 생기는 문제이고, 목록의 단일 출처(J1)는 본 개발에서 만든다.
