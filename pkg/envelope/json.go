package envelope

import (
	"encoding/json"
	"fmt"
	"time"
)

// Telemetry es el mensaje de drones/{id}/telemetry y del topic de Kafka telemetry.
type Telemetry struct {
	V        int       `json:"v"`
	DroneID  string    `json:"drone_id"`
	TS       time.Time `json:"ts"`
	Battery  *Battery  `json:"battery,omitempty"`
	GPS      *GPS      `json:"gps,omitempty"`
	Attitude *Attitude `json:"attitude,omitempty"`
}

type Battery struct {
	Percent float64 `json:"percent"`
	Voltage float64 `json:"voltage"`
}

type GPS struct {
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
	AltM float64 `json:"alt_m"`
	Fix  bool    `json:"fix"`
}

type Attitude struct {
	RollDeg  float64 `json:"roll_deg"`
	PitchDeg float64 `json:"pitch_deg"`
	YawDeg   float64 `json:"yaw_deg"`
}

// Validate revisa las reglas del contrato que el tipo de Go no garantiza.
func (t Telemetry) Validate() error {
	if err := checkVersion(t.V); err != nil {
		return err
	}
	if err := ValidateDroneID(t.DroneID); err != nil {
		return err
	}
	if t.TS.IsZero() {
		return fmt.Errorf("falta ts")
	}
	if b := t.Battery; b != nil && (b.Percent < 0 || b.Percent > 100 || b.Voltage < 0) {
		return fmt.Errorf("battery fuera de rango: %+v", *b)
	}
	if g := t.GPS; g != nil && (g.Lat < -90 || g.Lat > 90 || g.Lon < -180 || g.Lon > 180) {
		return fmt.Errorf("gps fuera de rango: %+v", *g)
	}
	if a := t.Attitude; a != nil && (a.RollDeg < -180 || a.RollDeg > 180 ||
		a.PitchDeg < -90 || a.PitchDeg > 90 || a.YawDeg < 0 || a.YawDeg >= 360) {
		return fmt.Errorf("attitude fuera de rango: %+v", *a)
	}
	return nil
}

// Detections es el resultado del cv-worker sobre un frame (topic de Kafka detections).
type Detections struct {
	V          int         `json:"v"`
	DroneID    string      `json:"drone_id"`
	FrameTS    time.Time   `json:"frame_ts"`
	FrameSeq   *uint64     `json:"frame_seq,omitempty"`
	Model      string      `json:"model"`
	LatencyMS  int64       `json:"latency_ms"`
	Detections []Detection `json:"detections"`
}

// Detection es un objeto encontrado. Box es [x1, y1, x2, y2] normalizado de 0 a 1.
type Detection struct {
	Label string     `json:"label"`
	Score float64    `json:"score"`
	Box   [4]float64 `json:"box"`
}

// MarshalJSON escribe los timestamps en el formato del contrato y nunca escribe
// "detections": null (una lista vacía también es un resultado).
func (d Detections) MarshalJSON() ([]byte, error) {
	type alias Detections
	a := struct {
		alias
		FrameTS string `json:"frame_ts"`
	}{alias(d), FormatTime(d.FrameTS)}
	if a.Detections == nil {
		a.Detections = []Detection{}
	}
	return json.Marshal(a)
}

// MarshalJSON escribe ts en el formato del contrato.
func (t Telemetry) MarshalJSON() ([]byte, error) {
	type alias Telemetry
	return json.Marshal(struct {
		alias
		TS string `json:"ts"`
	}{alias(t), FormatTime(t.TS)})
}

// Validate revisa las reglas del contrato que el tipo de Go no garantiza.
func (d Detections) Validate() error {
	if err := checkVersion(d.V); err != nil {
		return err
	}
	if err := ValidateDroneID(d.DroneID); err != nil {
		return err
	}
	if d.FrameTS.IsZero() {
		return fmt.Errorf("falta frame_ts")
	}
	if d.Model == "" {
		return fmt.Errorf("falta model")
	}
	if d.LatencyMS < 0 {
		return fmt.Errorf("latency_ms negativo: %d", d.LatencyMS)
	}
	if d.Detections == nil {
		return fmt.Errorf("falta detections (puede ser una lista vacía)")
	}
	for i, x := range d.Detections {
		if x.Label == "" {
			return fmt.Errorf("detections[%d]: falta label", i)
		}
		if x.Score < 0 || x.Score > 1 {
			return fmt.Errorf("detections[%d]: score fuera de 0..1: %v", i, x.Score)
		}
		for _, c := range x.Box {
			if c < 0 || c > 1 {
				return fmt.Errorf("detections[%d]: box fuera de 0..1: %v", i, x.Box)
			}
		}
		if x.Box[0] > x.Box[2] || x.Box[1] > x.Box[3] {
			return fmt.Errorf("detections[%d]: box con x1>x2 o y1>y2: %v", i, x.Box)
		}
	}
	return nil
}

// DecodeTelemetry parsea y valida un mensaje de telemetría.
func DecodeTelemetry(b []byte) (Telemetry, error) {
	var t Telemetry
	if err := json.Unmarshal(b, &t); err != nil {
		return t, err
	}
	return t, t.Validate()
}

// DecodeDetections parsea y valida un mensaje de detecciones.
func DecodeDetections(b []byte) (Detections, error) {
	var d Detections
	if err := json.Unmarshal(b, &d); err != nil {
		return d, err
	}
	return d, d.Validate()
}
