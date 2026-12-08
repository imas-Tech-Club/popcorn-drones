# popcorn-drones

Sistema self-hosted para **reconocer objetos, personas y vehículos** en imágenes tomadas desde un
drone (UAV). El primer objetivo es un MVP "de banco", sin hardware de vuelo: un simulador de cámara
publica imágenes, un pipeline MQTT → Kafka las lleva a un worker de visión en Go con ONNX, y una CLI
muestra lo que se detecta.

Arquitectura, diagramas y decisiones abiertas: [docs/architecture.md](docs/architecture.md).

## Estructura

| Carpeta | Contenido | Issue |
|---|---|---|
| `cmd/framesim` | Simulador de cámara (carpeta de JPEGs o webcam → MQTT) | #6 |
| `cmd/popcorn` | CLI del operador para ver detecciones en vivo | #8 |
| `services/mqtt-kafka-bridge` | Copia los topics MQTT a Kafka | #5 |
| `services/cv-worker` | Detección con ONNX Runtime sobre los frames de Kafka | #7 |
| `pkg/envelope` | Tipos compartidos de los mensajes | #3 |
| `contracts/` | Topics MQTT y Kafka, esquemas y ejemplos | #3, #4 |
| `infra/` | Docker Compose (Mosquitto + Kafka KRaft) y configuración | #2 |
| `models/` | Modelos `.onnx` (no se versionan) | #7 |
| `firmware/` | Firmware de la ESP32-CAM | #14 |
| `docs/` | Arquitectura y decisiones | #1 |

Cada componente de Go es un módulo propio, unidos con `go.work`. Así el worker de visión, que
necesita la librería nativa de ONNX Runtime, no obliga al resto a instalarla.

## Requisitos

- Go 1.24 o superior
- Docker con Compose v2 (para los brokers)
- `make` (opcional, para los atajos)

## Uso

```sh
cp .env.example .env   # variables de los brokers y los servicios
make help              # lista las tareas
make build             # compila todo a ./bin
make vet test          # chequeos
make fmt               # formatea el código
```

## Brokers locales

```sh
make up      # levanta Mosquitto y Kafka y crea los topics de Kafka
make smoke   # verifica que los dos brokers funcionen
make down    # frena, conserva los datos de Kafka
make reset   # frena y borra los datos de Kafka
```

| Broker | Desde la máquina | Desde un contenedor de la red de compose |
|---|---|---|
| Mosquitto (MQTT) | `localhost:1883` | `mosquitto:1883` |
| Kafka | `localhost:9092` | `kafka:29092` |

- Mosquitto acepta conexiones anónimas y sin TLS: es solo para el banco local.
- Kafka corre en un solo nodo en modo KRaft, sin ZooKeeper.
- Los dos servicios tienen healthchecks. `make up` vuelve cuando están sanos y los topics existen.
- Usar `localhost:9092` para programas que corren en la máquina y `kafka:29092` para servicios dentro
  de la red de compose. Kafka le indica al cliente a qué dirección reconectarse, así que usar la
  equivocada hace fallar al cliente después de la primera conexión.

## Topics de Kafka

Los crea [infra/kafka/create-topics.sh](infra/kafka/create-topics.sh). La creación automática de topics
está desactivada: los topics nuevos se agregan a ese script.

| Topic | Particiones | Retención |
|---|---|---|
| `frames.raw` | 3 | 1 hora |
| `detections` | 3 | 7 días (default de Kafka) |
| `telemetry` | 3 | 7 días (default de Kafka) |

Claves, consumer groups y el porqué de cada valor: [docs/kafka-topics.md](docs/kafka-topics.md).

## Agentes de código

[AGENTS.md](AGENTS.md) describe el proyecto para agentes de código. [CLAUDE.md](CLAUDE.md) lo importa.

Para trabajar en un solo componente: `cd services/cv-worker && go run .`

## Cómo contribuir

- Un PR por issue, con `Closes #N` en la descripción.
- Antes del PR: `make fmt-check vet test`. Si tocaste `infra/` o `scripts/`, también `make up && make smoke`.
- Si un cambio toca el formato de los mensajes, actualizar `contracts/` y `pkg/envelope` en el mismo PR.
