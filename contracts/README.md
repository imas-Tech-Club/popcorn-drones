# Contratos

Topics y formato de cada mensaje, con esquemas y ejemplos. Es la referencia común para el simulador,
el bridge, el worker y la CLI.

- **MQTT y formato de los mensajes:** [mqtt.md](mqtt.md) (issue #3)
- **Kafka:** topics, particiones, keys, consumer groups y retención en
  [docs/kafka-topics.md](../docs/kafka-topics.md) (issue #4)
- `schemas/`: JSON Schema (draft 2020-12) de la telemetría y las detecciones
- `examples/`: un mensaje de ejemplo de cada tipo

Los tipos en Go están en `pkg/envelope`, y sus tests validan los ejemplos de esta carpeta: si cambiás
un contrato, actualizá todo junto.
