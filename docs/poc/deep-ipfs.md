# MS12 PoC results (2026-12-19, agent run)

Plan: `docs/milestones.md` §5.4 (DEC-02, DEC-03). Development VM, k3s v1.37.3+k3s1, single node `ft-lgtm`, namespace
`poc-deep-ipfs` with default-deny ingress, removed after the run (`poc/deep-ipfs/cleanup.sh`). Kubo v0.43.2, Collector
contrib 0.167.0 and Tempo 3.1.2, pinned by digest as in `k8s/`. Three peers with ephemeral repositories: `source`,
`verifier-open` (may reach the source's swarm port inside the cluster) and `verifier-filtered` (`Swarm.AddrFilters` on
every private range, mDNS off, and a NetworkPolicy allowing egress only to DNS, the PoC Collector and public addresses).
Raw output stayed out of Git (`poc/deep-ipfs/out/`). Verdicts are the human's (`docs/validation.md` §3).

Runs: four on the same day. Run 1 had a provider-check bug, run 2 had no swarm ingress for `verifier-open`, so the
DI4/DI5 rows come from run 3 unless stated; the trace rows hold in runs 1 and 3.

## Observations

| Item | Observation |
|---|---|
| DI1 export | With `OTEL_TRACES_EXPORTER=otlp` and `OTEL_EXPORTER_OTLP_PROTOCOL=grpc`, Kubo spans reach Tempo through the Collector. Without the protocol variable Kubo would send `http/protobuf` (boxo v0.43.0 code), which the gRPC-only receiver of `k8s/` does not accept. The first seconds after start fail until the Collector is reachable; Kubo retries |
| DI1 resource | `service.name` is always `Kubo`; `OTEL_SERVICE_NAME` is not applied. Resource attributes: `service.name`, `service.version` (0.43.2) and the SDK attributes only, so two Kubo peers cannot be told apart by resource |
| DI2 add | An `add` RPC with a known `traceparent` (busybox `wget` inside the pod) produced 19 Kubo spans in that trace. The root Kubo span `POST /api/v0/` (otelhttp) has exactly the injected parent span ID (run 1 and run 3). The add went to the PoC source, not through the backend |
| DI2 other RPCs | `routing/findprovs` (56 spans) and `cat` (19 spans) on `verifier-open` also joined the injected trace IDs |
| DI3 add and pin | `CoreAPI.UnixfsAPI.Add`, `CoreUnix.Adder.AddAllAndPin`, `CoreUnix.Adder.AddFileNode`, `CoreUnix.Adder.PinRoot`, `CoreUnix.Adder.MaybePauseForGC` |
| DI3 blockstore | `Blockservice.blockService.AddBlock`, `AddBlocks`, `GetBlock`; `Blockservice.Session.GetBlock`; `Bitswap.NotifyNewBlocks` |
| DI3 routing | `KademliaDHT.*` (`IpfsDHT.SpawnQuery`, `QueryPeer`, `DialPeer`, `ProtocolMessenger.GetProviders`, `ProviderManager.GetProviders`, …), `ComposableParallel.FindProvidersAsync`, `DelegatedHTTPClient.FindProviders` |
| DI3 retrieval | `CoreAPI.UnixfsAPI.Get`, `CoreAPI.ResolvePath`, `CoreAPI.ResolveNode`, `Namesys.*`, `Path.basicResolver.ResolveToLastNode`, `Bitswap.Client.Session.GetBlock(s)`, `Bitswap.Client.Getter.*`, `Bitswap.NewSession` |
| DI3 not seen | No span for providing (announcing) a new CID to the DHT during add. Kubo's `tracing/doc.go` calls span names experimental |
| DI3 background | Kubo also traces its own DHT maintenance (`GetClosestPeers`, `RefreshManager.*`) in traces with no application parent: the Tempo search hit its limit of 1,000 Kubo traces within about 5 minutes for three peers. `ipfs` CLI calls (`kubectl exec … ipfs …`) add `Kubo-cli cmds.*` traces |
| DI3 attributes | Add: the add options (`chunker`, `pin`, `rawleaves`, …) and HTTP attributes (`client.address`, `network.peer.address`, `server.address`, `url.path`, `user_agent.original`). Routing: `PeerID`, `closestPeers`, `url.full` of the delegated routing request. No file name attribute was seen; the upload's file name travels in the multipart body only |
| DI4 filtered | Run 3: the source was found as a provider after 103 s (run 2: 42 s; run 1: found, time not measured). The verifier was connected to the source in 19 of 105 one-second samples, always through a relay (`…/p2p-circuit/p2p/<source>`), and the source listed the verifier after the run. Never on a private address |
| DI4 discovery | The relayed connection appeared only with the retrieval attempt: in run 3 the provider was found at 13:27:54 and the first sample with the source connected is 13:28:00, the samples before were all empty; run 1 shows the same order. Provider discovery itself ran with no connection to the source |
| DI4 open | `verifier-open` was already connected to the source on its pod address (`/ip4/10.42.0.229/udp/4001/quic-v1`) before the measurement, found it as a provider in 0.3 s and kept the direct connection |
| DI5 filtered | 0 of 300,000 bytes within the 30 s bound in all three runs, although the relayed connection existed. Not tested: whether hole punching could upgrade the relayed connection on another network (both peers sit behind the same VirtualBox NAT here) |
| DI5 open | 300,000 bytes in 0.31 s over the direct in-cluster connection; the control (explicit `swarm connect` to the pod address, fresh CID) 0.25 s |
| Discovery, repeated (run 4) | `discovery.sh`: the filtered verifier only, a fresh CID each time, `findprovs` every few seconds for up to 300 s, the peer list checked before each try. 10 of 10 found the source: 56 s for the first CID after start, then 1.3–11.6 s (median about 3 s). The source was never in the verifier's peer list before discovery (0 of 24 checks). Which router answered (DHT or the delegated HTTP router; both show up as spans) was not separated, and the first-CID delay after start was not investigated |
| Sampler (run 4) | `OTEL_TRACES_SAMPLER=parentbased_always_off` on every peer: the traced add still recorded 19 spans; Tempo held 1 Kubo trace over 30 minutes, against 1,000 within 5 minutes without the sampler. The environment variable is honoured by Kubo v0.43.2 |
| Cost | `kubectl top`, one sample at the end of run 3: source 4m CPU and 77 Mi, open verifier 3m and 77 Mi, filtered verifier 5m and 62 Mi, Collector 1m and 86 Mi. VM disk unchanged at 44 % after cleanup |
| Cleanup | `cleanup.sh` removed the namespace; nothing named `poc-deep-ipfs` is left |

## School network (2026-12-21, agent run)

Same VM setup and images on a 42 school computer, `discovery.sh 5` against `verifier-filtered`; a fresh 300,000-byte
CID each time, judged against the 180 s bound.

| Item | Observation |
|---|---|
| Discovery | 5 of 5 found: 63.4 s for the first CID after start, then 0.29, 0.44, 0.44 and 0.32 s |
| Connection before discovery | The source was in none of the 17 peer-list samples |
| Negative control | 2 CIDs that were computed but never added were not found (8 s limit) |
| In-cluster path | The verifier could not open TCP 4001 or 5001 on the source's pod address. An explicit `swarm connect` by peer ID succeeded, through a public relay (`p2p-circuit`) only |
| Repeat | That connection closed and both peer lists checked before each add: 5 more fresh CIDs found in 0.14–0.25 s. 3 CIDs added while it was open are not counted |
| Trace | The traced add recorded 19 spans |
| Not investigated | Why discovery after the first CID is faster than on the development network (1.3–11.6 s), and the first-CID delay after start |
| Cleanup | Namespace removed; the PoC code was removed from the repository afterwards (TS22) |

## Open for the human (resolved 2026-12-19)

Resolved by the human's decisions in `docs/milestones.md` §5.4: discovery only, no retrieval (DEC-07, DEC-08); NetworkPolicy
with `Swarm.AddrFilters` and mDNS off (DEC-04); `parentbased_always_off` on both peers (DEC-10). The notes below are
kept as they were written before those decisions.


- DI4 and DI5 cannot both hold here. Without any connection to the source, a fresh CID has no other holder, so the
  verifier retrieves nothing; with the in-cluster connection it retrieves in under a second, which measures the cluster
  network, not the public one. Whether a relayed connection counts as "directly connected" (DI4 reads the peer list,
  which shows it) decides the DI4 wording and DEC-04.
- Subject ch. VII asks for both halves of the bonus: Kubo traces linked to the application traces, and "how long it
  takes for content to propagate through the network". Provider discovery through the public DHT, without any
  connection to the source, is the part of propagation this environment could measure (42–103 s in runs 2 and 3).
- DI3 background traces: their volume needs a sampling or filtering decision before Kubo tracing reaches the product
  Tempo (31 GB disk).

## Verdicts

Recorded by the human (`rules/testing.md` TS2, TS23). DI1–DI5 approved by the human after reviewing the observations
above; recorded by the agent on the human's explicit delegation (2026-12-19). These rows cover the development
network; the school-network verdict on DI4–DI5 was recorded the same way (2026-12-21).

| Item | Verdict | Date |
|---|---|---|
| DI1 | pass | 2026-12-19 |
| DI2 | pass | 2026-12-19 |
| DI3 | pass | 2026-12-19 |
| DI4 | pass | 2026-12-19 |
| DI5 | pass | 2026-12-19 |
| DI4–DI5, school network | pass | 2026-12-21 |
