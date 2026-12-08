package envelope

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const examples = "../../contracts/examples"

func readExample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(examples, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestValidateDroneID(t *testing.T) {
	for _, id := range []string{"sim-01", "esp32cam-a", "d", "d7", strings.Repeat("a", 32)} {
		if err := ValidateDroneID(id); err != nil {
			t.Errorf("%q debería ser válido: %v", id, err)
		}
	}
	for _, id := range []string{"", "Sim-01", "sim_01", "-sim", "sim-", "sim/01", "sim+", "#", strings.Repeat("a", 33)} {
		if err := ValidateDroneID(id); !errors.Is(err, ErrInvalidDroneID) {
			t.Errorf("%q debería ser inválido, error: %v", id, err)
		}
	}
}

func TestTopicRoundTrip(t *testing.T) {
	for _, k := range []Kind{KindFrame, KindTelemetry, KindDetections} {
		topic, err := Topic("sim-01", k)
		if err != nil {
			t.Fatal(err)
		}
		id, kind, err := ParseTopic(topic)
		if err != nil || id != "sim-01" || kind != k {
			t.Errorf("%s: got (%q, %q, %v)", topic, id, kind, err)
		}
	}
	if got, _ := Topic("sim-01", KindFrame); got != "drones/sim-01/camera/jpeg" {
		t.Errorf("topic de frame: %s", got)
	}
	for _, bad := range []string{"drones/sim-01", "other/sim-01/telemetry", "drones/Sim/telemetry", "drones/sim-01/cmd/land", "drones/sim-01/camera/png"} {
		if _, _, err := ParseTopic(bad); err == nil {
			t.Errorf("%q debería fallar", bad)
		}
	}
	if _, err := Topic("bad id", KindFrame); err == nil {
		t.Error("Topic debería rechazar un id inválido")
	}
}

func TestFrameExampleHeaders(t *testing.T) {
	var h map[string]string
	if err := json.Unmarshal(readExample(t, "frame-kafka-headers.json"), &h); err != nil {
		t.Fatal(err)
	}
	m, err := FrameFromKafka(h)
	if err != nil {
		t.Fatal(err)
	}
	if m.DroneID != "sim-01" || *m.Seq != 1532 || *m.Width != 640 || *m.Height != 480 {
		t.Errorf("metadatos: %+v", m)
	}
	if got := m.KafkaHeaders(); !equalMaps(got, h) {
		t.Errorf("ida y vuelta:\n got %v\nwant %v", got, h)
	}
}

func TestFrameFromMQTT(t *testing.T) {
	recv := time.Date(2026, 11, 23, 18, 4, 5, 163e6, time.UTC)
	seq := uint64(7)
	src := FrameMeta{V: Version, TS: recv.Add(-40 * time.Millisecond), Seq: &seq}
	m, err := FrameFromMQTT("sim-01", src.MQTTProperties(), recv)
	if err != nil {
		t.Fatal(err)
	}
	if m.DroneID != "sim-01" || *m.Seq != 7 || !m.ReceivedTS.Equal(recv) || !m.CaptureTime().Equal(src.TS) {
		t.Errorf("metadatos: %+v", m)
	}
	if _, ok := m.KafkaHeaders()[PropWidth]; ok {
		t.Error("width no vino y no debería aparecer en los headers")
	}
}

func TestFrameFromMQTTWithoutProperties(t *testing.T) {
	// Cliente MQTT 3.1.1: sin user properties. El bridge completa v y received_ts.
	recv := time.Date(2026, 11, 23, 18, 0, 0, 0, time.UTC)
	m, err := FrameFromMQTT("esp32cam-a", nil, recv)
	if err != nil {
		t.Fatal(err)
	}
	if m.V != Version || !m.TS.IsZero() || m.Seq != nil || !m.CaptureTime().Equal(recv) {
		t.Errorf("metadatos: %+v", m)
	}
}

func TestFrameRejects(t *testing.T) {
	base := map[string]string{"v": "1", "drone_id": "sim-01"}
	cases := map[string]map[string]string{
		"sin v":         {"drone_id": "sim-01"},
		"v futura":      {"v": "2", "drone_id": "sim-01"},
		"id inválido":   {"v": "1", "drone_id": "SIM"},
		"ts inválido":   with(base, "ts", "ayer"),
		"seq negativo":  with(base, "seq", "-1"),
		"width cero":    with(base, "width", "0"),
		"height no int": with(base, "height", "alto"),
	}
	for name, h := range cases {
		if _, err := FrameFromKafka(h); err == nil {
			t.Errorf("%s: debería fallar", name)
		}
	}
	if _, err := FrameFromKafka(map[string]string{"v": "2", "drone_id": "sim-01"}); !errors.Is(err, ErrUnsupportedVersion) {
		t.Errorf("v futura debería dar ErrUnsupportedVersion: %v", err)
	}
}

func TestTelemetryExample(t *testing.T) {
	tel, err := DecodeTelemetry(readExample(t, "telemetry.json"))
	if err != nil {
		t.Fatal(err)
	}
	if tel.Battery == nil || tel.GPS == nil || tel.Attitude == nil {
		t.Fatalf("faltan bloques: %+v", tel)
	}
	assertJSONRoundTrip(t, "telemetry.json", tel)
}

func TestDetectionsExample(t *testing.T) {
	d, err := DecodeDetections(readExample(t, "detections.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Detections) != 2 || *d.FrameSeq != 1532 {
		t.Fatalf("detecciones: %+v", d)
	}
	assertJSONRoundTrip(t, "detections.json", d)
}

func TestDetectionsEmptyListIsWrittenAsArray(t *testing.T) {
	d := Detections{V: Version, DroneID: "sim-01", FrameTS: time.Now(), Model: "m"}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"detections":[]`) {
		t.Errorf("se esperaba una lista vacía: %s", b)
	}
	if _, err := DecodeDetections(b); err != nil {
		t.Errorf("una lista vacía es válida: %v", err)
	}
}

func TestDetectionsRejects(t *testing.T) {
	ok := func() Detections {
		return Detections{V: Version, DroneID: "sim-01", FrameTS: time.Now(), Model: "m",
			Detections: []Detection{{Label: "car", Score: 0.5, Box: [4]float64{0.1, 0.1, 0.2, 0.2}}}}
	}
	if err := ok().Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*Detections){
		"v futura":       func(d *Detections) { d.V = 2 },
		"sin model":      func(d *Detections) { d.Model = "" },
		"sin frame_ts":   func(d *Detections) { d.FrameTS = time.Time{} },
		"latencia < 0":   func(d *Detections) { d.LatencyMS = -1 },
		"detections nil": func(d *Detections) { d.Detections = nil },
		"score > 1":      func(d *Detections) { d.Detections[0].Score = 1.2 },
		"box fuera":      func(d *Detections) { d.Detections[0].Box[2] = 1.5 },
		"box invertida":  func(d *Detections) { d.Detections[0].Box = [4]float64{0.5, 0.1, 0.2, 0.2} },
		"label vacío":    func(d *Detections) { d.Detections[0].Label = "" },
	}
	for name, mutate := range cases {
		d := ok()
		mutate(&d)
		if err := d.Validate(); err == nil {
			t.Errorf("%s: debería fallar", name)
		}
	}
}

func TestTelemetryRejects(t *testing.T) {
	ok := func() Telemetry { return Telemetry{V: Version, DroneID: "sim-01", TS: time.Now()} }
	cases := map[string]func(*Telemetry){
		"sin ts":       func(x *Telemetry) { x.TS = time.Time{} },
		"batería 120%": func(x *Telemetry) { x.Battery = &Battery{Percent: 120, Voltage: 12} },
		"lat 100":      func(x *Telemetry) { x.GPS = &GPS{Lat: 100} },
		"yaw 360":      func(x *Telemetry) { x.Attitude = &Attitude{YawDeg: 360} },
	}
	for name, mutate := range cases {
		x := ok()
		mutate(&x)
		if err := x.Validate(); err == nil {
			t.Errorf("%s: debería fallar", name)
		}
	}
}

// assertJSONRoundTrip comprueba que volver a serializar v da el mismo JSON que el ejemplo.
func assertJSONRoundTrip(t *testing.T, name string, v any) {
	t.Helper()
	got, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readExample(t, name), &b); err != nil {
		t.Fatal(err)
	}
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Errorf("%s no sobrevive ida y vuelta:\n got %s\nwant %s", name, ja, jb)
	}
}

func with(m map[string]string, k, v string) map[string]string {
	c := clone(m)
	c[k] = v
	return c
}

func equalMaps(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}
