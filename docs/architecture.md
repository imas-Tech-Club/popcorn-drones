# Arquitectura del MVP de banco

> **Estado: propuesta para discutir (issue #1).** Este documento explica cómo pensamos el sistema y
> qué decisiones hay que tomar. No es una implementación: sirve para que todo el equipo entienda el
> flujo y para cerrar las decisiones de la sección "Decisiones a tomar" antes de escribir código.

## Qué queremos lograr

Un sistema **self-hosted** que recibe imágenes de una cámara montada en un drone (UAV) y **reconoce
lo que aparece**: personas, vehículos, animales, objetos. El MVP es "de banco": no vuela nada. Una
laptop simula la cámara y todo corre en la red local.

- **Etapa 1 (este MVP):** simulador de cámara → pipeline → detecciones en la terminal.
- **Etapa 2:** reemplazar el simulador por una ESP32-CAM real (#12, #13, #14) sin cambiar el resto.
- **Más adelante:** modelos específicos (por ejemplo agro, #11) cambiando solo el archivo `.onnx`.

La idea central es que **cada pieza se puede cambiar sin tocar las otras**: la fuente de imágenes,
el modelo y la forma de mostrar resultados están desacoplados por los brokers de mensajes.

## Vista general

```mermaid
flowchart LR
    subgraph Fuente["Fuente de imágenes"]
        SIM["framesim<br/>(carpeta / webcam)<br/>#6"]
        ESP["ESP32-CAM<br/>(etapa 2, #14)"]
    end

    subgraph Banco["Banco local (docker compose, #2)"]
        MQ[("Mosquitto<br/>MQTT")]
        BR["mqtt-kafka-bridge<br/>Go, #5"]
        KF[("Kafka<br/>KRaft")]
    end

    CV["cv-worker<br/>Go + ONNX Runtime<br/>#7"]
    CLI["popcorn CLI<br/>#8"]

    SIM -- "JPEG" --> MQ
    ESP -. "JPEG" .-> MQ
    MQ --> BR --> KF
    KF -- "frames.raw" --> CV
    CV -- "detections" --> KF
    KF -- "detections" --> CLI
```

### Recorrido de un frame

```mermaid
sequenceDiagram
    autonumber
    participant S as framesim
    participant M as Mosquitto
    participant B as bridge
    participant K as Kafka
    participant W as cv-worker
    participant C as CLI

    S->>M: publish drones/sim-01/camera/jpeg (JPEG + metadatos)
    M->>B: entrega (suscripción drones/+/camera/jpeg)
    B->>K: produce frames.raw (key = drone_id)
    K->>W: consume (grupo cv-worker)
    W->>W: decodificar → 640×640 → modelo → NMS
    W->>K: produce detections (key = drone_id)
    K->>C: consume (grupo cli-debug)
    C->>C: imprime tabla: hora, drone, clase, confianza, caja
```

## Piezas

| Pieza | Qué hace | Carpeta | Issue |
|---|---|---|---|
| framesim | Publica JPEGs desde una carpeta o la webcam, a N FPS | `cmd/framesim` | #6 |
| Mosquitto | Broker MQTT: protocolo liviano, pensado para dispositivos chicos como la ESP32 | `infra/` | #2 |
| mqtt-kafka-bridge | Copia los topics MQTT elegidos a Kafka, con el sobre acordado | `services/mqtt-kafka-bridge` | #5 |
| Kafka | Log durable: guarda los mensajes, permite varios consumidores y volver a procesar | `infra/` | #2, #4 |
| cv-worker | Corre el modelo de detección sobre cada frame y publica las detecciones | `services/cv-worker` | #7 |
| popcorn CLI | Muestra las detecciones en vivo (tabla o `--json`) | `cmd/popcorn` | #8 |
| contratos | Topics y formato de los mensajes | `contracts/`, `pkg/envelope` | #3, #4 |

### ¿Por qué MQTT **y** Kafka?

Es la pregunta que más va a aparecer, así que conviene tenerla clara:

- **MQTT** es lo que puede hablar una ESP32: cliente chico, poca memoria, tolera WiFi inestable.
  Kafka no tiene un cliente razonable para un microcontrolador.
- **Kafka** guarda los mensajes en disco y los puede leer varios consumidores, cada uno a su ritmo.
  Eso permite sumar consumidores (CLI, grabador, un segundo modelo, un dashboard) sin tocar el drone,
  y **reprocesar** frames viejos con otro modelo.
- El **bridge** es la frontera entre el "mundo dispositivo" y el "mundo backend".

Para un solo drone en el banco, Kafka es más de lo estrictamente necesario: el worker podría
suscribirse directo a MQTT. Lo dejamos porque es parte de lo que queremos aprender y porque escala a
una flota sin rediseñar. Si en algún momento frena el avance, el plan B es que el worker lea de MQTT
y Kafka se sume después.

## Decisiones a tomar

Cada decisión tiene una recomendación, pero se cierra en equipo. Cuando se acuerde, se marca en el
issue #1 y, si hace falta, se agrega un ADR corto en `docs/adr/`.

### 1. Estructura del monorepo

**Propuesta (ya armada en #10):**

```
cmd/framesim            simulador de cámara (#6)
cmd/popcorn             CLI del operador (#8)
services/mqtt-kafka-bridge  (#5)
services/cv-worker      (#7)
pkg/envelope            tipos compartidos de los mensajes
contracts/              documentación de topics y esquemas (#3, #4)
infra/                  docker compose, mosquitto.conf, scripts de Kafka (#2)
models/                 modelos .onnx (no se versionan)
firmware/               ESP32 (#14)
docs/                   arquitectura y ADRs
```

Un módulo de Go por componente, unidos con `go.work`. Así el `cv-worker`, que necesita cgo y la
librería nativa de ONNX Runtime, no obliga a nadie a instalarla para compilar el bridge o la CLI.

### 2. Formato del mensaje (sobre)

Todos los mensajes llevan los mismos metadatos. Propuesta:

| Campo | Tipo | Ejemplo | Para qué |
|---|---|---|---|
| `v` | int | `1` | Versión del contrato |
| `drone_id` | string | `sim-01` | Quién lo mandó; es la key en Kafka |
| `ts` | string RFC 3339 | `2026-11-23T18:04:05.120Z` | Cuándo se capturó |
| `seq` | int | `1532` | Número de frame, para detectar pérdidas |
| `content_type` | string | `image/jpeg` | Qué hay en el payload |
| `width`, `height` | int | `640`, `480` | Tamaño de la imagen |

**¿Cómo viaja el JPEG?** Hay tres opciones:

| Opción | Cómo | A favor | En contra |
|---|---|---|---|
| A. JSON con base64 | `{"drone_id":..., "payload":"/9j/4AAQ..."}` | Fácil de leer y depurar | +33 % de tamaño; la ESP32 tiene que codificar base64 |
| B. Binario + metadatos aparte | Payload = JPEG crudo. Metadatos en el topic (MQTT 3.1.1) o en *user properties* (MQTT 5) y en *headers* de Kafka | Sin overhead; la ESP32 manda los bytes tal cual | Requiere MQTT 5 para metadatos ricos; menos "a la vista" |
| C. Protobuf | Un mensaje con campos + bytes | Compacto y tipado | Más tooling; overkill para el MVP |

**Recomendación: B** (adoptada en #3, ver `contracts/mqtt.md`). El frame es el mensaje más pesado y el que más se repite, y la ESP32 tiene
poca memoria. Los metadatos van en *user properties* de MQTT 5 y el bridge los pasa a *headers* de
Kafka. Las **detecciones** y la **telemetría** sí van en JSON (son chicas y conviene leerlas a ojo).

Ejemplo de detección (topic `detections`):

```json
{
  "v": 1,
  "drone_id": "sim-01",
  "frame_ts": "2026-11-23T18:04:05.120Z",
  "frame_seq": 1532,
  "model": "yolo11n-coco",
  "latency_ms": 84,
  "detections": [
    {"label": "person", "score": 0.91, "box": [0.12, 0.30, 0.25, 0.80]},
    {"label": "car",    "score": 0.67, "box": [0.55, 0.40, 0.95, 0.70]}
  ]
}
```

`box` en coordenadas normalizadas `[x1, y1, x2, y2]` (0 a 1), para que no dependa del tamaño de la imagen.

### 3. Visión: Go + ONNX Runtime vs sidecar en Python

| Opción | A favor | En contra |
|---|---|---|
| **Go + ONNX Runtime** (bindings con cgo) | Un solo lenguaje; un binario; fácil de desplegar | Preprocesamiento y NMS hay que escribirlos a mano; los bindings de Go son menos usados; cgo complica compilar en Windows |
| **Sidecar en Python** (onnxruntime / ultralytics) | Ecosistema maduro; NMS y preprocesamiento resueltos; fácil probar modelos | Dos lenguajes; un contenedor más; más memoria |

**Recomendación:** ir por **Go + ONNX**, como propone el issue, pero **validarlo primero con una
prueba aislada** (cargar un YOLO de COCO exportado a ONNX, correrlo sobre una foto, imprimir cajas).
Es el punto más riesgoso del proyecto. Si en esa prueba aparecen problemas serios, pasar al sidecar
en Python: como el worker solo habla con Kafka, el resto del sistema no cambia.

**Modelo inicial:** un YOLO "nano" preentrenado en COCO (80 clases: persona, auto, bicicleta, perro,
etc.). Alcanza para el objetivo de "reconocer cosas" sin entrenar nada. Cambiar de modelo = cambiar
el `.onnx` y la lista de clases.

### 4. Kafka: KRaft vs ZooKeeper

**Recomendación: KRaft, un solo nodo.** ZooKeeper está deprecado en Kafka moderno y suma un
contenedor más. Para el banco alcanza con 1 broker, 1–3 particiones por topic y retención corta
(por ejemplo 1 hora o 1 GB para `frames.raw`).

### 5. Ritmo y tamaño de las imágenes

**Recomendación: 1–5 FPS, 640 px de ancho, JPEG calidad ~80.** Un frame así pesa ~40–80 KB: a 5 FPS
son ~400 KB/s, nada para una red local. 640 px coincide con la entrada típica de YOLO, así que no
se pierde detalle al redimensionar. Un YOLO nano en CPU tarda decenas de milisegundos por imagen,
así que 5 FPS es alcanzable; si el worker no da abasto, Kafka acumula y se ve como *lag* del grupo.

### 6. MQTT: QoS y versión

**Recomendación:** MQTT 5 (por las *user properties*). Frames con **QoS 0** (si se pierde uno no
importa, llega el siguiente) y telemetría/comandos con **QoS 1**.

## Topics y contratos

Definidos en [contracts/mqtt.md](../contracts/mqtt.md) (#3) y [docs/kafka-topics.md](kafka-topics.md) (#4).

| Capa | Topic | Contenido |
|---|---|---|
| MQTT | `drones/{id}/camera/jpeg` | JPEG crudo + metadatos en user properties (QoS 0) |
| MQTT | `drones/{id}/telemetry` | JSON (batería, GPS, actitud; simulado al principio) (QoS 1) |
| MQTT | `drones/{id}/events/detections` | Espejo opcional de las detecciones |
| MQTT | `drones/{id}/cmd/#` | Reservado para comandos futuros |
| Kafka | `frames.raw` | Frames, key = `drone_id`, metadatos en headers |
| Kafka | `detections` | Detecciones en JSON, key = `drone_id` |
| Kafka | `telemetry` | Telemetría en JSON, key = `drone_id` |

Usar `drone_id` como key garantiza que los mensajes de un mismo drone queden en orden dentro de una
partición.

## Qué queda fuera del MVP

Apps móviles, ROS, dashboard web, TLS, ruteo de flota, control de vuelo, modelos entrenados por
nosotros.

## Riesgos

| Riesgo | Impacto | Mitigación |
|---|---|---|
| Bindings de ONNX Runtime en Go inmaduros o difíciles de instalar | Bloquea #7 | Prueba aislada temprana; plan B sidecar en Python |
| Kafka agrega complejidad para un equipo que recién arranca | Frena el avance | Compose listo (#2) y doc de comandos; plan B: worker directo de MQTT |
| Contratos sin cerrar | Retrabajo en #5, #6, #8 | Cerrar #3 y #4 primero, usando este doc como base |
| Hardware tarda en llegar | Atrasa la etapa 2 | La etapa 1 no depende del hardware; investigar compras (#12) en paralelo |
