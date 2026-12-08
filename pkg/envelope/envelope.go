// Package envelope tendrá los tipos compartidos de los mensajes (sobre MQTT/Kafka).
//
// El formato definitivo se acuerda en #1 y #3; ver docs/architecture.md. Este paquete
// existe desde #10 para que el bridge, el worker y la CLI importen un solo lugar.
package envelope

// Version es la versión del contrato de mensajes. Se incrementa ante cambios incompatibles.
const Version = 0
