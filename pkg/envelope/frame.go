package envelope

import (
	"fmt"
	"strconv"
	"time"
)

// Nombres de las user properties de MQTT 5 y de los headers de Kafka de un frame.
const (
	PropVersion    = "v"
	PropDroneID    = "drone_id" // solo en Kafka: en MQTT el id sale del topic
	PropTS         = "ts"
	PropSeq        = "seq"
	PropWidth      = "width"
	PropHeight     = "height"
	PropReceivedTS = "received_ts" // solo en Kafka: lo agrega el bridge
)

// FrameMeta son los metadatos de un frame. El JPEG viaja aparte, como payload.
// Los campos opcionales usan punteros (o el valor cero de time.Time) cuando no vinieron.
type FrameMeta struct {
	V          int
	DroneID    string
	TS         time.Time // momento de captura; cero si la placa no tiene hora
	Seq        *uint64
	Width      *int
	Height     *int
	ReceivedTS time.Time // cuándo lo recibió el bridge; cero antes del bridge
}

// CaptureTime devuelve TS si está, y si no ReceivedTS.
func (m FrameMeta) CaptureTime() time.Time {
	if !m.TS.IsZero() {
		return m.TS
	}
	return m.ReceivedTS
}

// MQTTProperties devuelve las user properties que publica la fuente (ESP32 o framesim).
func (m FrameMeta) MQTTProperties() map[string]string {
	p := map[string]string{PropVersion: strconv.Itoa(m.V)}
	if !m.TS.IsZero() {
		p[PropTS] = FormatTime(m.TS)
	}
	if m.Seq != nil {
		p[PropSeq] = strconv.FormatUint(*m.Seq, 10)
	}
	if m.Width != nil {
		p[PropWidth] = strconv.Itoa(*m.Width)
	}
	if m.Height != nil {
		p[PropHeight] = strconv.Itoa(*m.Height)
	}
	return p
}

// KafkaHeaders devuelve los headers que escribe el bridge en frames.raw.
func (m FrameMeta) KafkaHeaders() map[string]string {
	h := m.MQTTProperties()
	h[PropDroneID] = m.DroneID
	if !m.ReceivedTS.IsZero() {
		h[PropReceivedTS] = FormatTime(m.ReceivedTS)
	}
	return h
}

// FrameFromMQTT arma los metadatos de un frame recibido por MQTT. droneID sale del topic
// (ver ParseTopic) y received es la hora de recepción. Si el cliente no mandó user properties
// (MQTT 3.1.1), asume v=1, como dice el contrato.
func FrameFromMQTT(droneID string, props map[string]string, received time.Time) (FrameMeta, error) {
	if len(props) == 0 {
		props = map[string]string{PropVersion: strconv.Itoa(Version)}
	}
	props = clone(props)
	props[PropDroneID] = droneID
	props[PropReceivedTS] = FormatTime(received)
	return FrameFromKafka(props)
}

// FrameFromKafka lee los metadatos de un frame desde los headers de frames.raw.
func FrameFromKafka(h map[string]string) (FrameMeta, error) {
	var m FrameMeta
	var err error
	if m.V, err = atoi(h, PropVersion, true); err != nil {
		return m, err
	}
	if err := checkVersion(m.V); err != nil {
		return m, err
	}
	m.DroneID = h[PropDroneID]
	if err := ValidateDroneID(m.DroneID); err != nil {
		return m, err
	}
	if m.TS, err = timeProp(h, PropTS); err != nil {
		return m, err
	}
	if m.ReceivedTS, err = timeProp(h, PropReceivedTS); err != nil {
		return m, err
	}
	if s, ok := h[PropSeq]; ok {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return m, fmt.Errorf("%s inválido: %q", PropSeq, s)
		}
		m.Seq = &n
	}
	for _, f := range []struct {
		name string
		dst  **int
	}{{PropWidth, &m.Width}, {PropHeight, &m.Height}} {
		if _, ok := h[f.name]; !ok {
			continue
		}
		n, err := atoi(h, f.name, true)
		if err != nil {
			return m, err
		}
		if n <= 0 {
			return m, fmt.Errorf("%s debe ser positivo: %d", f.name, n)
		}
		*f.dst = &n
	}
	return m, nil
}

func atoi(h map[string]string, key string, required bool) (int, error) {
	s, ok := h[key]
	if !ok {
		if required {
			return 0, fmt.Errorf("falta %s", key)
		}
		return 0, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("%s inválido: %q", key, s)
	}
	return n, nil
}

func timeProp(h map[string]string, key string) (time.Time, error) {
	s, ok := h[key]
	if !ok {
		return time.Time{}, nil
	}
	t, err := ParseTime(s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s inválido: %q", key, s)
	}
	return t, nil
}

func clone(m map[string]string) map[string]string {
	c := make(map[string]string, len(m)+2)
	for k, v := range m {
		c[k] = v
	}
	return c
}
