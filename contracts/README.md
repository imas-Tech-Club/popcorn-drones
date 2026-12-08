# Contratos

Acá se documentan los topics y el formato de cada mensaje, con ejemplos. Es la referencia común
para el simulador, el bridge, el worker y la CLI.

- **MQTT:** árbol de topics, QoS, formato del frame y la telemetría → issue #3
- **Kafka:** topics, particiones, keys, consumer groups y retención → issue #4

El borrador está en [docs/architecture.md](../docs/architecture.md#topics-borrador-se-cierra-en-3-y-4).
Los tipos en Go correspondientes viven en `pkg/envelope`.
