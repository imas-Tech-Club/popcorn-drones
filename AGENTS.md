# AGENTS.md

## Project

popcorn-drones is a framework for drone camera pipelines:

1. A frame source (ESP32 or a simulator) publishes JPEG frames to MQTT.
2. A bridge copies MQTT messages into Kafka.
3. A CV worker reads frames from Kafka and writes detections back to Kafka.
4. A CLI prints the detections.

The architecture is in issue #1. Work is tracked in GitHub issues, and each one has its tasks and acceptance criteria. Read the issue before you change code for it.

## What exists today

- `infra/docker-compose.yml`: Mosquitto, Kafka (single node, KRaft) and `kafka-init`, a one-shot service that creates the topics.
- `infra/kafka/create-topics.sh`: the list of Kafka topics.
- `scripts/smoke-test.sh`: checks that both brokers work.
- `docs/kafka-topics.md`: topic design.
- `docs/architecture.md`: MVP architecture and open decisions (issue #1).

Each Go component is its own module, tied together by `go.work` (issue #10):

| Folder | Component | Issue |
|---|---|---|
| `cmd/framesim` | Camera simulator (JPEG folder or webcam → MQTT) | #6 |
| `cmd/popcorn` | Operator CLI that tails detections | #8 |
| `services/mqtt-kafka-bridge` | Copies MQTT topics into Kafka | #5 |
| `services/cv-worker` | ONNX Runtime detection on Kafka frames | #7 |
| `pkg/envelope` | Shared message types, topic helpers and validation | #3 |
| `contracts/` | MQTT and Kafka topics, schemas, examples | #3, #4 |

Message contracts are in `contracts/mqtt.md`; use `pkg/envelope` instead of building topics or payloads by hand. If you change a contract, update the doc, `contracts/schemas`, `contracts/examples` and `pkg/envelope` in the same PR. The service modules are placeholders for now. `.env.example` lists the variables the services will read.

## Commands

```bash
make up      # start brokers and create topics
make smoke   # check that both brokers work
make down    # stop, keep data
make reset   # stop and delete Kafka data
```

```bash
make build   # build every Go module into ./bin
make vet test
make fmt-check
```

Run `make up && make smoke` after changing anything in `infra/` or `scripts/`, and `make fmt-check vet test` after changing Go code.

## Connection details

| Broker | From the host | From a container in the compose network |
|---|---|---|
| MQTT | `localhost:1883` | `mosquitto:1883` |
| Kafka | `localhost:9092` | `kafka:29092` |

There is no authentication and no TLS.

## Kafka

- Topics: `frames.raw`, `detections`, `telemetry`. Automatic topic creation is disabled, so add new topics to `infra/kafka/create-topics.sh`.
- Use `drone_id` as the record key.
- Consumer groups: `cv-worker` reads `frames.raw` and `cli-debug` reads `detections`.
- Details are in `docs/kafka-topics.md`. Update it when you change topics.

## Out of scope for the MVP (issue #1)

Mobile apps, ROS, web dashboard, TLS, fleet routing.
