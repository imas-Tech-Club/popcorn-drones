// Package envelope tiene los tipos compartidos de los mensajes que viajan por MQTT y Kafka.
//
// El contrato está en contracts/mqtt.md (issue #3). Si cambiás algo acá, actualizá también ese
// documento, los esquemas y los ejemplos de contracts/: los tests validan los ejemplos.
package envelope

import (
	"errors"
	"fmt"
	"regexp"
	"time"
)

// Version es la versión del contrato de mensajes. Se incrementa ante cambios incompatibles.
const Version = 1

// TimeFormat es el formato de todos los timestamps: RFC 3339 en UTC con milisegundos.
const TimeFormat = "2006-01-02T15:04:05.000Z07:00"

// FormatTime devuelve t en el formato del contrato.
func FormatTime(t time.Time) string { return t.UTC().Format(TimeFormat) }

// ParseTime acepta cualquier timestamp RFC 3339 (con o sin fracción de segundo).
func ParseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339Nano, s) }

var (
	// ErrInvalidDroneID indica un id que no cumple las reglas de contracts/mqtt.md.
	ErrInvalidDroneID = errors.New("drone_id inválido")
	// ErrUnsupportedVersion indica un mensaje con un "v" que este código no conoce.
	ErrUnsupportedVersion = errors.New("versión de contrato no soportada")
)

var droneIDPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,30}[a-z0-9])?$`)

// ValidateDroneID devuelve ErrInvalidDroneID si id no cumple las reglas del contrato.
func ValidateDroneID(id string) error {
	if !droneIDPattern.MatchString(id) {
		return fmt.Errorf("%w: %q (1 a 32 caracteres a-z, 0-9 y '-', sin guion al principio ni al final)", ErrInvalidDroneID, id)
	}
	return nil
}

func checkVersion(v int) error {
	if v != Version {
		return fmt.Errorf("%w: v=%d (se esperaba %d)", ErrUnsupportedVersion, v, Version)
	}
	return nil
}
