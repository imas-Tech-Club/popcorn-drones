# Contratos MQTT y formato de los mensajes

Issue #3. Es la referencia para quien publica (ESP32 #14, framesim #6), para el bridge (#5) y para
quien consume desde Kafka (cv-worker #7, CLI #8). Los topics de Kafka están en
[docs/kafka-topics.md](../docs/kafka-topics.md) (#4). Los tipos en Go están en `pkg/envelope`.

Versión del contrato: **1**.

## Resumen

| Topic MQTT | Contenido | QoS | Retain | Pasa a Kafka |
|---|---|---|---|---|
| `drones/{id}/camera/jpeg` | JPEG crudo; metadatos en *user properties* | 0 | no | `frames.raw` |
| `drones/{id}/telemetry` | JSON ([esquema](schemas/telemetry.schema.json)) | 1 | no | `telemetry` |
| `drones/{id}/events/detections` | JSON ([esquema](schemas/detections.schema.json)), espejo opcional | 0 | no | no |
| `drones/{id}/cmd/#` | Reservado para comandos futuros. Nadie lo usa en el MVP | — | — | no |

El bridge se suscribe a `drones/+/camera/jpeg` y `drones/+/telemetry`. En Kafka, la key de cada
registro es el `{id}` del topic.

Se usa **MQTT 5** (Mosquitto 2 lo soporta) por las *user properties*. Los frames van con QoS 0
porque si se pierde uno llega el siguiente; la telemetría con QoS 1 porque es chica y se quiere
entera.

## Identificador del drone (`{id}`)

- Entre 1 y 32 caracteres: minúsculas `a-z`, dígitos `0-9` y guion `-`.
- Empieza con letra o dígito. No termina en guion.
- Expresión regular: `^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`
- Ejemplos válidos: `sim-01`, `esp32cam-a`, `d7`. Inválidos: `Sim-01`, `sim_01`, `-sim`, `sim/01`.

Así el id nunca choca con los comodines de MQTT (`+`, `#`), ni con el separador `/`, y sirve tal cual
como key de Kafka, nombre de archivo o etiqueta de métricas. Convención: `sim-NN` para simuladores,
`esp32cam-X` para placas.

## Frames: `drones/{id}/camera/jpeg`

**Payload:** los bytes del JPEG, sin codificar (opción B de `docs/architecture.md`). No hay JSON ni
base64: es el mensaje más pesado y más frecuente, y la ESP32 lo manda tal cual sale de la cámara.

**Metadatos:** como *user properties* de MQTT 5. Todos los valores son texto.

| Propiedad | Obligatoria | Ejemplo | Qué es |
|---|---|---|---|
| `v` | sí | `1` | Versión del contrato |
| `ts` | no | `2026-11-23T18:04:05.120Z` | Momento de captura, RFC 3339 en UTC |
| `seq` | no | `1532` | Número de frame, creciente, para detectar pérdidas |
| `width` | no | `640` | Ancho en píxeles |
| `height` | no | `480` | Alto en píxeles |

- `content_type` no se manda: el topic ya dice que es `image/jpeg`.
- `ts` es opcional porque una placa sin hora sincronizada (sin SNTP) no la tiene. El bridge siempre
  agrega `received_ts`, la hora en que le llegó el frame, así que los consumidores usan `ts` si está
  y si no `received_ts`.
- `seq` vuelve a 0 si la placa se reinicia. Un `seq` menor al anterior es un reinicio, no una pérdida.
- Un cliente que solo habla MQTT 3.1.1 (sin user properties) puede publicar igual: el bridge
  completa `v=1` y `received_ts`. Se pierden `ts`, `seq` y el tamaño.

**En Kafka (`frames.raw`):** key = `{id}`, value = los mismos bytes del JPEG, y headers con las
propiedades de arriba más `drone_id` y `received_ts`. Ejemplo:
[examples/frame-kafka-headers.json](examples/frame-kafka-headers.json).

Para publicar un frame a mano:

```sh
mosquitto_pub -V mqttv5 -h localhost -t drones/sim-01/camera/jpeg -q 0 -f foto.jpg \
  -D publish user-property v 1 \
  -D publish user-property ts 2026-11-23T18:04:05.120Z \
  -D publish user-property seq 1
```

## Telemetría: `drones/{id}/telemetry`

JSON con [este esquema](schemas/telemetry.schema.json). Al principio la simula framesim (#6).

```json
{
  "v": 1,
  "drone_id": "sim-01",
  "ts": "2026-11-23T18:04:05.000Z",
  "battery": {"percent": 87, "voltage": 11.9},
  "gps": {"lat": -34.6037, "lon": -58.3816, "alt_m": 42.5, "fix": true},
  "attitude": {"roll_deg": 1.2, "pitch_deg": -3.4, "yaw_deg": 270.0}
}
```

`v`, `drone_id` y `ts` son obligatorios. `battery`, `gps` y `attitude` son opcionales y cada uno se
manda completo o no se manda. Ejemplo: [examples/telemetry.json](examples/telemetry.json).

## Detecciones

Las produce el cv-worker (#7) en el topic de Kafka `detections` y las lee la CLI (#8). Si más
adelante hace falta verlas desde MQTT, el mismo JSON se publica en `drones/{id}/events/detections`.
[Esquema](schemas/detections.schema.json) y [ejemplo](examples/detections.json).

| Campo | Tipo | Qué es |
|---|---|---|
| `v` | entero | Versión del contrato |
| `drone_id` | texto | Drone del frame |
| `frame_ts` | RFC 3339 | `ts` del frame, o su `received_ts` si no tenía |
| `frame_seq` | entero, opcional | `seq` del frame, si tenía |
| `model` | texto | Nombre del modelo, por ejemplo `yolo11n-coco` |
| `latency_ms` | entero | Tiempo de inferencia del frame |
| `detections` | lista | Puede estar vacía: "no vi nada" también es un resultado |
| `detections[].label` | texto | Clase, tal como la nombra el modelo |
| `detections[].score` | 0 a 1 | Confianza |
| `detections[].box` | `[x1, y1, x2, y2]` | Caja en coordenadas normalizadas (0 a 1), origen arriba a la izquierda |

## Reglas de versión

- Todo mensaje lleva `v`. Hoy es `1`.
- **No cambia `v`:** agregar un campo opcional. Los consumidores ignoran los campos que no conocen.
- **Cambia `v`:** sacar o renombrar un campo, cambiar su tipo o su significado, o volver obligatorio
  uno opcional.
- Un consumidor que recibe un `v` que no conoce descarta el mensaje y lo registra en el log; no se cae.
- Cada cambio de contrato actualiza en el mismo PR este documento, los esquemas, los ejemplos y
  `pkg/envelope`. Los tests de `pkg/envelope` validan los ejemplos.
