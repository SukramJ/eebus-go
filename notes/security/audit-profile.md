# Security audit profile

What a security audit of this fork starts from. It is the input of the owner's
`security-audit` method, which several repositories share and which is kept
outside this one. The page describes structure, assumptions and decisions. It
never names an open finding. Report a vulnerability privately: one in the fork's
own commits under *Security* in the fork's repository, one in upstream code as
[CONTRIBUTING.md](../../CONTRIBUTING.md) says.

This is branch `eebus2mqtt` of a fork of enbility/eebus-go; [FORK.md](../../FORK.md)
lists what it adds. The profile lives in the fork only. eebus-go is a library: it
sets the EEBus service up (`service/`) and implements use cases on top of
spine-go and ship-go. It opens no socket and decodes no wire format itself.
"Entry points" are therefore the functions that receive decoded data or events of
a remote device, and an "attacker" is whoever can cause them through a consumer.
The known consumer of the fork is go-eebus2mqtt, the home's side of a §14a EnWG
installation; the slices follow what its program (not its tests) imports.

## What is worth protecting

1. **The verdict on a write.** A limit or failsafe value takes effect only after
   the consumer approved exactly that write.
2. **The limit, the failsafe values and the heartbeat state** as the consumer
   reads them: a forged or suppressed one throttles the home or breaks the
   owner's duty to the grid operator.
3. **The trust decision** for a remote device, passed between ship-go and the
   consumer.
4. **Availability of the consumer process.** Handlers run on goroutines of
   spine-go; a panic there ends the whole program.
5. **Certificate, private key and pairing secret** in `Configuration`.

## Attackers

| Attacker | Has | In scope |
| --- | --- | --- |
| Paired device that misbehaves (control box, meter) | SPINE discovery data, writes, notifies and replies, any order, any optional field missing | yes, the reference attacker |
| Second paired device | the same, at the same time as the first | yes: effects on the first one's writes, heartbeat and data |
| Device on the local network, not paired | mDNS records, a SHIP connection and a pairing request | yes, for what `service/` passes on and decides; transport and handshake belong to ship-go |
| The program that uses the library | configuration, callbacks, measured values | no, but a trap in the interface is a result |

## Entry points

| Entry point | Default | Protection | Code |
| --- | --- | --- | --- |
| Question whether an untrusted device may wait for trust | denied | `UserIsAbleToApproveOrCancelPairingRequests` | `AllowWaitingForTrust` in `service/service_hub.go` |
| Automatic trust: auto accept, SHIP Pairing Service | off; off without a `PairingConfig` | the caller's choice; listener mode requires a replay store | `SetAutoAccept` in `service/service.go`, `NewConfiguration` in `api/configuration.go` |
| Visible mDNS services, pairing state, connect and disconnect | on | none here, passed to the consumer | `service/service_hub.go` |
| Hand-over of a trusted connection to SPINE | on | ship-go calls it after the handshake | `SetupRemoteService` in `service/service_hub.go` |
| Write of a limit | with the use case | held until the consumer answers | `loadControlWriteCB`, `ApproveOrDeny…Limit` in `usecases/cs/lpc`, `usecases/cs/lpp` |
| Write of failsafe values | with the use case | held until the consumer answers | `deviceConfigurationWriteCB` there, `ConfigurationWriteRequiresApproval` in `usecases/internal/deviceconfiguration.go` |
| Heartbeat, binding and connect events | with the use case | entity type `GridGuard` or `CEM` | `HandleEvent` in `usecases/cs/*/events.go`, `IsHeartbeat` in `usecases/internal/heartbeat.go` |
| Use case and discovery data of a remote device | on | actor, entity type and server features are matched | `useCaseDataUpdate` in `usecases/usecase/events.go` |
| Measurements, descriptions and configuration of a remote meter | with the use case | entity type; value state is checked by the getters | `usecases/ma/mgcp`, `usecases/ma/mpc`, `features/client/`, `features/internal/` |
| Values served to a remote device (grid connection point) | with the use case | registered as read-only functions; any entity type may be the reader | `AddFeatures` and `Update` in `usecases/gcp/mgcp` |

## Outbound connections

None of its own. ship-go connects to registered remote devices and announces the
service by mDNS, on the port and interfaces in `Configuration`: port 4711 when
none is given, all interfaces and all mDNS providers unless restricted.

## Expected from libraries

| Module | Expectation |
| --- | --- |
| ship-go | no SPINE data before trust; frame sizes, handshake time and connections are limited; the SKI it reports is the one of the peer's certificate |
| spine-go | a write reaches a callback only from the bound device; it is applied only when every callback approved it, and refused after a timeout; an event names the device that sent it; stored data is returned as a copy |

`go.mod` names the upstream versions. go-eebus2mqtt replaces both modules by the
owner's forks, so the code that runs there is not the code this repository's own
tests run against.

## Expected by consumers

From the profile and code of go-eebus2mqtt; an audit here confirms or rejects each.

- A malformed or missing field is an error, never a panic.
- A write reaches the consumer only from the bound device, and nothing is stored
  that it has not approved.
- A value is attributed to the device, entity and measurement it belongs to.

## What consumers must do themselves

- Decide who is trusted, and keep the list, the key and the pairing secret.
- Answer every pending write, and check values and durations: the use cases pass
  them on without a range check.
- Add an approval callback of their own for writes no use case recognises; the
  use cases approve those.
- Decide which device's heartbeat counts, and run the state machine for "init"
  and "failsafe". The library only reports.
- Treat names, identifiers and descriptions of remote devices as foreign text.

## Checks that already run

| Check | Covers | Does not cover |
| --- | --- | --- |
| `.github/workflows/fork.yml`: build, vet, tests with the race detector | pushes and pull requests to `eebus2mqtt` | the consumer's combination of the three forks |
| `.github/workflows/default.yml`: build, tests with the race detector, golangci-lint, gosec | upstream pushes and pull requests; lint and gosec report without failing the job | pushes to `eebus2mqtt` |
| Unit tests with mocks, race tests in `usecases/usecase` | expected messages, concurrent events | hostile messages; there is no fuzz test |
| `integration_tests/` | recorded device messages, approval of a configuration write | hostile peers |
| Tests of go-eebus2mqtt (`internal/eebus`, `internal/conformance`) | LPC, LPP, MGCP and MPC against a test box, with all three forks | use cases it does not use |
| GitHub secret scanning with push protection | known secret formats | logic |

## Accepted by decision

| Decision | Where it is recorded |
| --- | --- |
| The fork carries fixes for go-eebus2mqtt only; everything else stays as upstream has it | `FORK.md` |
| Auto accept exists, without any interaction | README, "SHIP implementation notes" |
| Only PIN state "none" is supported | README, the same section |
| A write that does not concern the use case is approved by it | comments at `loadControlWriteCB` and `deviceConfigurationWriteCB` |
| `UseCaseAvailable=false` of a remote device is ignored, as the test specification asks | comment in `useCaseDataUpdate`, `usecases/usecase/events.go` |
| With several matching entities, the heartbeat is taken from the one that binds to the limit server | comments in `deviceConnected`, `usecases/cs/*/events.go` |

## Slices

Topic letters are those of the method's catalogue: A authentication, B
authorization, D network position, E parsers and wire formats, I secrets, J
concurrency and lifetime, K supply chain. Lines are without tests.

| # | Slice | Files | Lines | Topics | Last audit |
| --- | --- | --- | --- | --- | --- |
| 1 | Service set-up and trust | `service/`, `api/` | 1,659 | A, D, I, J | 2026-12-31 (`4df1b7b`) |
| 2 | Limits, failsafe values, heartbeat (Controllable System) | `usecases/cs/lpc/`, `usecases/cs/lpp/`; `features/server/`: `feature.go`, `loadcontrol.go`, `deviceconfiguration.go`; `features/internal/`: `helper.go`, `loadcontrol.go`, `deviceconfiguration.go`, `devicediagnosis.go`; `features/client/`: `feature.go`, `devicediagnosis.go`; `usecases/internal/`: `deviceconfiguration.go`, `heartbeat.go`, `helper.go`; `usecases/api/`: `api.go`, `types.go`, `cs_lpc.go`, `cs_lpp.go` | 3,612 | B, E, J | 2026-12-31 (`4df1b7b`) |
| 3 | Matching of remote use cases, data read from a remote meter (Monitoring Appliance) | `usecases/usecase/`, `usecases/ma/mgcp/`, `usecases/ma/mpc/`; `features/client/` and `features/internal/`: `measurement.go`, `electricalconnection.go`; `features/client/deviceconfiguration.go`; `usecases/internal/measurement.go`; `usecases/api/`: `ma_mgcp.go`, `ma_mpc.go` | 2,612 | E, J | 2026-12-31 (`4df1b7b`) |
| 4 | Values served to a remote device (Grid Connection Point) | `usecases/gcp/mgcp/`; `features/server/`: `measurement.go`, `electricalconnection.go`; `usecases/internal/electricalConnection.go`; `usecases/api/gcp_mgcp.go` | 2,006 | B, E, J | 2026-12-31 (`4df1b7b`) |
| 5 | Delivery | `.github/`, `.golangci.yml`, `.mockery.yaml`, `go.mod`, `go.sum`, `FORK.md`, `keys/` (example certificates) | about 240 without `keys/` | I, K | 2026-12-31 (`4df1b7b`) |

In no slice:

- `usecases/cem/`, `usecases/ma/mdt/` and their interfaces in `usecases/api/`:
  go-eebus2mqtt does not import them.
- `usecases/eg/`, `usecases/mu/mpc/` and their interfaces: go-eebus2mqtt uses
  them only in its tests, to play the control box and the meter.
- `usecases/internal/loadcontrol.go`, `usecases/internal/manufacturerdata.go`,
  `features/server/devicediagnosis.go`, and in `features/client/` and
  `features/internal/` the files for device classification, identification,
  incentive table, smart energy management and time series, plus
  `features/client/loadcontrol.go`: compiled in with their package, called by no
  use case above.
- `examples/`, `mocks/`, `usecases/mocks/`, `integration_tests/`: demos, generated
  code and tests.

If a consumer starts to use one of these use cases, it gets a slice of its own.
