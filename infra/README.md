# Infra

Stack local del banco (#2): Mosquitto (MQTT) y Kafka en modo KRaft, con Docker Compose.

- `docker-compose.yml`: los dos brokers y `kafka-init`, que crea los topics y termina.
- `kafka/create-topics.sh`: lista de topics de Kafka (#4). Diseño en `docs/kafka-topics.md`.
- `mosquitto/mosquitto.conf`: configuración de Mosquitto.

Se maneja con `make up`, `make smoke`, `make down` y `make reset` desde la raíz.
