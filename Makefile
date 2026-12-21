export PROJECT_ROOT=$(shell pwd)

# Docker выбирает контекст до того, как Compose загружает .env.
ifneq ($(wildcard .env),)
DOCKER_CONTEXT ?= $(shell sed -n 's/^DOCKER_CONTEXT=//p' .env)
export DOCKER_CONTEXT
endif

.PHONY: docker-start docker-stop pg-up pg-down pg-clean
.PHONY: migrate-create migrate-up migrate-down migrate-down-all migrate-version migrate-force

# Запустить системную службу Docker.
docker-start:
	sudo systemctl start docker.service

# Остановить Docker для всей системы и исключить повторный запуск через сокет.
docker-stop:
	sudo systemctl stop docker.service docker.socket

# Запустить PostgreSQL и дождаться готовности базы данных.
pg-up:
	docker compose up -d --wait postgres

# Остановить и удалить контейнер PostgreSQL, сохранив данные.
pg-down:
	docker compose down postgres

# После подтверждения остановить PostgreSQL и удалить только папку out/pgdata.
pg-clean:
	@set -e; \
	printf 'Удалить папку out/pgdata со всеми данными PostgreSQL? Введите «да» для подтверждения: '; \
	if ! read -r answer || [ "$$answer" != "да" ]; then \
		echo 'Очистка отменена.'; \
		exit 0; \
	fi; \
	if [ -L ./out ] || [ -L ./out/pgdata ]; then \
		echo 'Очистка отменена: out или out/pgdata является символической ссылкой.' >&2; \
		exit 1; \
	fi; \
	docker compose down postgres; \
	if [ -d ./out/pgdata ] && [ ! -w ./out/pgdata ]; then \
		docker compose run --rm --no-deps --user 0 postgres \
			chown -R "$$(id -u):$$(id -g)" /var/lib/postgresql/data; \
	fi; \
	rm -rf -- ./out/pgdata

# Создать пару SQL-файлов без запуска базы. Пример: make migrate-create name=init
migrate-create: export MIGRATION_NAME := $(name)
migrate-create:
	@case "$$MIGRATION_NAME" in ''|*[!a-zA-Z0-9_]*) \
		echo 'Укажите имя миграции, например make migrate-create name=create_users' >&2; exit 1;; \
	esac; \
	docker compose run --rm --user "$$(id -u):$$(id -g)" migrate-create "$$MIGRATION_NAME"

# Применить все новые SQL-миграции.
migrate-up:
	docker compose run --rm migrate up

# Откатить только последнюю миграцию.
migrate-down:
	docker compose run --rm migrate down 1

# Откатить все миграции после встроенного запроса подтверждения (y/N).
migrate-down-all:
	docker compose run --rm migrate down

# Показать текущую версию схемы базы данных.
migrate-version:
	docker compose run --rm migrate version

# Задать версию без выполнения SQL и снять отметку dirty после ручного восстановления.
migrate-force: export MIGRATION_VERSION := $(version)
migrate-force:
	@case "$$MIGRATION_VERSION" in -1) ;; ''|*[!0-9]*) \
		echo 'Укажите номер версии, например make migrate-force version=1' >&2; exit 1;; \
	esac; \
	docker compose run --rm migrate force "$$MIGRATION_VERSION"

.PHONY: backend-start backend-stop frontend-start frontend-stop start stop

# Запуск и остановка приложения без изменения состояния PostgreSQL.
start: backend-start frontend-start
stop: frontend-stop backend-stop

backend-start: port = 8080
backend-start: prepare = go build -o out/api ./cmd/api
backend-start: command = "$(CURDIR)/out/api"
frontend-start: port = 5173
frontend-start: prepare = test -x frontend/node_modules/.bin/vite || npm --prefix frontend ci
frontend-start: environment = --setenv="API_TARGET=$$API_TARGET"
frontend-start: command = npm --prefix frontend run dev -- --host 127.0.0.1 --strictPort

# systemd управляет всей группой процессов, включая дочерние процессы npm.
backend-start frontend-start: %-start:
	@set -e; \
	unit=bambam-$*; \
	if systemctl --user is-active --quiet "$$unit"; then \
		echo "$$unit уже запущен"; exit 0; \
	fi; \
	port_open() { bash -c 'exec 3<>/dev/tcp/127.0.0.1/$(port)' 2>/dev/null; }; \
	if port_open; then echo 'Порт $(port) занят' >&2; exit 1; fi; \
	$(prepare); \
	since=$$(date +%s); \
	systemd-run --user --same-dir --collect --service-type=exec --unit="$$unit" \
		--setenv=PATH $(environment) $(command); \
	for attempt in $$(seq 1 50); do \
		systemctl --user is-active --quiet "$$unit" || break; \
		if port_open; then echo "$$unit доступен на 127.0.0.1:$(port)"; exit 0; fi; \
		sleep 0.2; \
	done; \
	echo "$$unit не открыл порт $(port)" >&2; \
	systemctl --user stop "$$unit" 2>/dev/null || true; \
	journalctl --user -u "$$unit" --since="@$$since" -n 10 --no-pager; exit 1

backend-stop frontend-stop: %-stop:
	@if systemctl --user is-active --quiet bambam-$*; then \
		systemctl --user stop bambam-$*; \
	else \
		echo 'bambam-$* уже остановлен'; \
	fi
