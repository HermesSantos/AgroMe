.PHONY: up down reindex reset

up:
	docker compose up --build

down:
	docker compose down

# Reindexa todas as pastas em docs/ mantendo a stack rodando.
reindex:
	docker compose run --rm ingest

# Apaga as tabelas chunks e bases, recria o schema e reindexa todas as pastas em docs/.
reset:
	docker compose up -d db
	docker compose exec -T db psql -U rag -d rag -c "DROP TABLE IF EXISTS chunks, bases;"
	docker compose run --rm ingest
