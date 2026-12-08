package envelope

import (
	"fmt"
	"strings"
)

// Kind es el tipo de mensaje según el último tramo del topic MQTT.
type Kind string

const (
	KindFrame      Kind = "camera/jpeg"
	KindTelemetry  Kind = "telemetry"
	KindDetections Kind = "events/detections"
)

// Suscripciones del bridge (#5): todos los drones.
const (
	SubscribeFrames    = "drones/+/camera/jpeg"
	SubscribeTelemetry = "drones/+/telemetry"
)

// Topics de Kafka (#4, docs/kafka-topics.md).
const (
	KafkaFrames     = "frames.raw"
	KafkaDetections = "detections"
	KafkaTelemetry  = "telemetry"
)

// QoS de MQTT por tipo de mensaje.
const (
	QoSFrame      byte = 0
	QoSTelemetry  byte = 1
	QoSDetections byte = 0
)

// Topic arma el topic MQTT de un drone para un tipo de mensaje.
func Topic(droneID string, kind Kind) (string, error) {
	if err := ValidateDroneID(droneID); err != nil {
		return "", err
	}
	switch kind {
	case KindFrame, KindTelemetry, KindDetections:
		return "drones/" + droneID + "/" + string(kind), nil
	}
	return "", fmt.Errorf("tipo de mensaje desconocido: %q", kind)
}

// ParseTopic separa un topic MQTT concreto en drone y tipo de mensaje.
func ParseTopic(topic string) (droneID string, kind Kind, err error) {
	rest, ok := strings.CutPrefix(topic, "drones/")
	if !ok {
		return "", "", fmt.Errorf("topic fuera de drones/: %q", topic)
	}
	droneID, k, ok := strings.Cut(rest, "/")
	if !ok {
		return "", "", fmt.Errorf("topic sin tipo de mensaje: %q", topic)
	}
	if err := ValidateDroneID(droneID); err != nil {
		return "", "", err
	}
	switch Kind(k) {
	case KindFrame, KindTelemetry, KindDetections:
		return droneID, Kind(k), nil
	}
	return "", "", fmt.Errorf("tipo de mensaje desconocido en %q", topic)
}
