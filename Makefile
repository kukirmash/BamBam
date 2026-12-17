export PROJECT_ROOT=$(shell pwd)

.PHONY: pg-up pg-down pg-clean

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
