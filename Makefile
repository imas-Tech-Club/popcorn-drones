# Tareas comunes del monorepo. Los módulos de Go se listan en go.work.
MODULES := $(shell go work edit -json | grep '"DiskPath"' | cut -d'"' -f4)
# Módulos con binario (todo menos las librerías de pkg/)
APPS := $(filter-out ./pkg/%,$(MODULES))
COMPOSE := docker compose -f infra/docker-compose.yml

.PHONY: help build vet fmt fmt-check test up down reset smoke

help: ## Lista las tareas disponibles
	@grep -E '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-12s %s\n", $$1, $$2}'

# --- Código Go ---

build: ## Compila todos los módulos a ./bin
	@mkdir -p bin
	@for m in $(APPS); do echo "build $$m"; (cd $$m && go build -o $(CURDIR)/bin/ .) || exit 1; done

vet: ## go vet en todos los módulos
	@for m in $(MODULES); do (cd $$m && go vet ./...) || exit 1; done

test: ## go test en todos los módulos
	@for m in $(MODULES); do (cd $$m && go test ./...) || exit 1; done

fmt: ## Formatea el código Go
	gofmt -w .

fmt-check: ## Falla si hay código sin formatear
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

# --- Brokers locales (infra/docker-compose.yml) ---

up: ## Levanta Mosquitto y Kafka y crea los topics
	$(COMPOSE) up -d --wait
	$(COMPOSE) wait kafka-init

down: ## Frena los brokers, conserva los datos de Kafka
	$(COMPOSE) down

reset: ## Frena los brokers y borra los datos de Kafka
	$(COMPOSE) down -v

smoke: ## Verifica que los dos brokers funcionen
	./scripts/smoke-test.sh
