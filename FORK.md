# SukramJ/eebus-go — fork notes

This fork exists only to pin fixes for
[go-eebus2mqtt](https://github.com/SukramJ/go-eebus2mqtt) until upstream
carries equivalents. It is not a development fork; report issues upstream
at [enbility/eebus-go](https://github.com/enbility/eebus-go).

Branch `eebus2mqtt` = upstream tag `v0.8.0` plus, in `features/internal`,
`usecases/usecase`, `usecases/internal`, `usecases/cs` and `usecases/cem`:

| Commit | Subject | Upstream |
| --- | --- | --- |
| a54bceb | fix(usecase): look up and modify available entity scenarios atomically (by Björn, from bjoe10/eebus-go e942e6c) | enbility/eebus-go#274 |
| 239cbd8 | fix(usecase): return a copy from RemoteEntitiesScenarios | enbility/eebus-go#401, PR #402 |
| f85da2c | fix(usecase): sort a copy of the required server features | enbility/eebus-go#403, PR #404 |
| c287392 | fix(cs): subscribe the heartbeat when the binding event comes first | enbility/eebus-go#405, PR #406 |
| f87136b | fix(features): accept remote data with missing elements | not reported yet |
| 8d1599c | fix(usecase): report one change per entity and use case message | not reported yet |
| 53d8b4c | fix(cs): decide on everything a write changes | not reported yet |
| a7a5163 | fix(cs): deny a write with a message counter that is in use | not reported yet |

`.golangci.yml` is migrated to the format of golangci-lint 2, and the lint step of
`default.yml` uses the action that runs it: version 1 does not read a module of
Go 1.25.

Tags: `v0.8.0-sukramj.N`. The module path stays `github.com/enbility/eebus-go`;
consumers use a `replace` directive. License: MIT, unchanged (see LICENSE).
