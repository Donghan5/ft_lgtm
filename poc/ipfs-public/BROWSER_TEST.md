# ipfs.io 브라우저 테스트

> 대체됨 (2026-12-10). 학교 망에서는 `ipfs.io`가 안 된다고 보고 `ipfs.orbitor.dev`로 확인한다. `../ipfs-k8s/RESULTS.md` §3.4 참고.

`ipfs.io`는 자동 요청을 거부하므로 사람이 확인한다(`RESULTS.md` §3). 공식 M2 기록은 `docs/validation.md`에 남긴다.

## 방법

1. 프로젝트 폴더에서 VM을 켜고 스크립트를 실행한다. Kubo가 꺼져 있으면 켜고, 새 링크를 만든다.

   ```sh
   vagrant up
   vagrant ssh -c /vagrant/poc/ipfs-public/browser_test.sh
   ```

2. 출력된 `link`를 노트북과 **다른 망의 기기**에서 연다. 예: Wi-Fi를 끈 휴대폰.
   노트북이 그 휴대폰의 핫스팟을 쓰면 같은 망이므로 다른 휴대폰을 쓴다.
3. `main.c`와 `output.txt`가 보이고 `output.txt`의 내용이 `expected`와 같으면 성공이다.
4. 2분 안에 안 열리면 새로고침을 한 번 하고, 그래도 안 되면 실패로 적는다.

테스트가 끝날 때까지 VM을 켜 둔다. 출력은 `logs/browser.log`에 쌓인다.

## 결과 판단

| `ipfs.io` | 로그의 `pinata` | 뜻 |
|---|---|---|
| 성공 | 무관 | 현재 NAT 구성으로 M2 조건이 가능함 |
| 실패 | `ok` | 공개는 되지만 `ipfs.io`에서는 안 열림. 다음으로 bridged + IPv6를 시험 |
| 실패 | `not reachable` | 공개 자체가 안 됨. VM의 인터넷 연결과 `~/ipfs-poc/daemon.log`를 먼저 확인 |

## 기록 (사람이 작성)

| 날짜 | 기기 / 망 | CID 앞부분 | 성공 여부 | 걸린 시간 / 화면에 나온 오류 |
|---|---|---|---|---|
| | | | | |
