# SukramJ/eebus-go — fork notes

This fork exists only to pin fixes for
[go-eebus2mqtt](https://github.com/SukramJ/go-eebus2mqtt) until upstream
carries equivalents. It is not a development fork; report issues upstream
at [enbility/eebus-go](https://github.com/enbility/eebus-go).

Branch `eebus2mqtt` = upstream tag `v0.8.0` plus, in `usecases/usecase` and `usecases/cs`:

| Commit | Subject | Upstream |
| --- | --- | --- |
| a54bceb | fix(usecase): look up and modify available entity scenarios atomically (by Björn, from bjoe10/eebus-go e942e6c) | enbility/eebus-go#274 |
| 239cbd8 | fix(usecase): return a copy from RemoteEntitiesScenarios | enbility/eebus-go#401, PR #402 |
| f85da2c | fix(usecase): sort a copy of the required server features | enbility/eebus-go#403, PR #404 |
| c287392 | fix(cs): subscribe the heartbeat when the binding event comes first | enbility/eebus-go#405, PR #406 |

Tags: `v0.8.0-sukramj.N`. The module path stays `github.com/enbility/eebus-go`;
consumers use a `replace` directive. License: MIT, unchanged (see LICENSE).
