# B5 컴파일러 Landlock PoC 결과

2026-12-11. VM(Linux 6.8.0-86) 안 k3s의 Pod에서 실행. wasi-sdk 34.0, Go 1.27.5, `golang.org/x/sys` v0.50.0.
Pod는 K1 설정(비루트 uid 10050, capability 없음, `RuntimeDefault` seccomp, 읽기 전용 루트)이다.
결정은 §6. `docs/validation.md`는 사람이 기록한다.

## 1. 결론

**가능하다.** B5를 MUST로 올렸다.

| B5의 질문 | 결과 |
|---|---|
| 커널 지원 | 지원. Landlock ABI 4 |
| `RuntimeDefault` seccomp와 호환 | 호환. 권한 추가 없이 동작 |
| `x/sys/unix`로 충분한가 | 충분. `go-landlock` 불필요. 래퍼 함수가 없어 syscall을 직접 호출(약 60줄) |
| 정상 컴파일에 영향 | 없음. 소스 34개의 결과(모듈, 진단, 종료 코드)가 Landlock 없을 때와 동일 |
| 비용 | 컴파일+링크 중앙값 차이 약 2 ms (약 125 ms 중) |
| 규칙 적용 실패 시 | 컴파일러를 실행하지 않고 종료(허용 경로 하나가 없는 경우로 확인) |

## 2. 막은 것

사용자 C 코드만으로 서버 파일을 빼낼 수 있다. `#include`, `#embed`, `.incbin` 모두 Landlock 없이는 실제로 샜고, 켜면 모두 막혔다.

| 대상 | Landlock 없음 | 있음 |
|---|---|---|
| 다른 요청의 소스 (경로를 아는 경우) | 유출 | 차단 |
| backend가 읽을 수 있는 파일 | 유출 | 차단 |
| `../../`로 상위 경로 접근 | 유출 | 차단 |
| `/proc/<pid>/root/...` 경유 | 유출 | 차단 |

`/proc/<pid>/environ`은 clang으로는 Landlock 없이도 새지 않았다. 직접 읽는 프로그램으로 시험하면 Landlock이 막는다.

컴파일러가 장악된 경우를 흉내 낸 프로그램으로도 21가지를 시험했다(파일 읽기·쓰기·삭제·이동, workspace 안의 파일 실행, symlink, TCP 등).
모두 Landlock 없이는 성공하고 켜면 실패했다.

## 3. 막지 못하는 것

장악된 컴파일러 프로세스가 할 수 있는 일이다. C 소스만으로 하는 방법은 찾지 못했다.

| 항목 | 설명 |
|---|---|
| backend에 시그널 전송 | 같은 UID라 backend를 죽일 수 있다. Landlock 시그널 제한은 이 커널에 없다(ABI 6부터) |
| MPTCP, UDP | TCP는 막히지만 이 둘은 통과한다. **Landlock을 네트워크 차단 수단으로 믿으면 안 되고**, 네트워크 정책(N2)에 맡긴다 |
| `stat`, `chmod` | 파일 존재 확인과 권한 변경은 가능하다. 내용은 읽을 수 없다 |

## 4. B4 자원 제한 측정

| 제한 | 측정 | 후보 값 |
|---|---|---|
| 메모리: `RLIMIT_DATA` (B4는 `RLIMIT_AS`, 아래 참고) | `hello`는 64 MB부터 통과. 100 B짜리 공격 소스는 제한 없이 60 s에 최대 1.8 GB 사용 | 1 GB |
| `RLIMIT_FSIZE` | 51 B 소스로 400 MB 파일을 만들 수 있다(배열 초기화). 16 MB 제한에서 15 MB는 통과, 17 MB는 실패 | 16 MB |
| `RLIMIT_CPU` | 공격 소스가 시간 안에 안 끝남 | 15 s (컴파일 시간 제한과 동일) |
| `RLIMIT_NOFILE` | 8부터 통과 | 64 |
| `RLIMIT_NPROC` | 24부터 모든 측정에서 통과. 16~20은 실행마다 다름(`wasm-ld`가 thread를 여러 개 만듦) | 64, 아래 조건 필요 |

후보 값으로 소스 34개가 같은 결과를 내고, 공격 소스 3개가 모두 중단됐다.

**`RLIMIT_AS`는 Go helper와 맞지 않는다.** 1 GB로 걸었을 때 정상 소스의 링크가 한 번 실패했다. 제한을 건 뒤 `exec` 직전에 Go 런타임이
메모리를 더 요청하다가 종료됐다(`runtime: out of memory`, `syscall.Exec` 안에서 발생). Go가 예약한 가상 주소까지 세기 때문으로 보인다.
이후 500회 시험에서는 재현되지 않아 드문 문제다. `RLIMIT_DATA`는 예약만 한 주소를 세지 않고, 메모리 공격도 막는다. A10에서도 같은 이유로 선택했다.

**`RLIMIT_NPROC`는 UID가 같은 다른 Pod의 프로세스까지 센다.** 같은 UID의 다른 Pod에 프로세스 40개를 띄우자 32 이하에서는 링크가 실패하고 64에서도 실패한 적이 있다(`logs/test.log`).
backend는 다른 Pod와 겹치지 않는 UID를 써야 한다. VM의 `vagrant` 사용자와 Kubo가 1000을 쓰므로 1000은 피한다.

## 5. 본 개발에 반영할 것

- 허용 경로: 툴체인·`/usr/lib`·`/usr/lib64` 읽기와 실행, `/etc/ld.so.cache` 읽기, `/dev/null`, 자기 workspace 읽기와 쓰기(실행 불가).
- Landlock은 호출한 OS thread에만 걸린다(자원 제한은 프로세스 전체). `runtime.LockOSThread` 후 같은 thread에서 `exec`해야 한다.
- 제한에 걸린 clang은 **crash 출력에 명령줄과 `/opt/...` 경로를 남긴다**(`-fno-crash-diagnostics`로도 안 막힘). S3을 지키려면
  툴체인 경로 제거만으로는 부족하고, 비정상 종료 때는 출력을 버리고 고정 문구를 줘야 한다.
- **링크는 clang 대신 `wasm-ld`를 직접 실행한다.** clang으로 링크하면 시간 초과로 강제 종료할 때마다 `wasm-ld` 좀비가 남는다(5회 중 5개).
  컨테이너의 PID 1이 회수하지 않으면 계속 쌓여 `RLIMIT_NPROC`를 다 쓰고 모든 컴파일이 실패한다. R3("좀비를 남기지 않는다") 위반이기도 하다.
  직접 실행하면 0개이고, 만들어진 모듈 27개는 clang으로 링크한 것과 같다. 인자는 `support_test.go`의 `linkArgv`.

## 6. 결정 (2026-12-11 사용자 승인)

`rules/security.md`와 `docs/specifications/application.md` §4, §4.2에 반영했다.

| # | 결정 |
|---|---|
| 1 | B5를 V에서 MUST로 변경 |
| 2 | B4 자원 제한은 §4의 후보 값을 초기 값으로 사용. 메모리는 `RLIMIT_AS` 대신 `RLIMIT_DATA` |
| 3 | backend UID는 10050 |
| 4 | 컴파일러가 crash하면 출력을 버리고 고정 문구로 응답 |

## 7. 재현

VM 안에서 실행한다. A2의 wasi-sdk(`~/a2`)와 Wasmtime PoC의 Go(`~/wgo`)가 필요하다. 약 15분 걸린다.

```sh
cd /vagrant/poc/landlock
./run.sh
```

로그: `logs/test.log`. 제거: `sudo k3s kubectl delete namespace b5-poc`

## 8. 한계

- 툴체인은 이미지에 넣지 않고 VM 폴더를 읽기 전용으로 마운트했다. 시험용 `ubuntu:24.04`는 제품 이미지 선택이 아니다.
- `wasm-ld`도 큰 입력에서는 메모리를 많이 쓴다(400 MB 배열에서 802 MB). 후보 값에서는 그런 입력이 컴파일 단계에서 막힌다.
- Landlock이 없는 커널에서의 동작은 시험하지 않았다. VM 커널이 고정되어 있어 해당하지 않는다고 본다.
- 리뷰: Codex 2회, 둘 다 `safe to ship: no`(1회차 high 1·med 6, 2회차 med 5). 모두 수정했고 2회 제한 때문에 재리뷰는 하지 않았다.
  Gemini는 실행하지 않았다(agy 1.5.28이 차단 규칙 하나를 무효로 처리해 읽기 전용을 보장할 수 없음).
