# Migrations

Apply migrations to local Postgres:

```bash
psql -h localhost -U postgres -d audit -f 001_init.sql
```

Or with Docker:

```bash
docker exec -i <postgres_container> psql -U postgres -d audit -f - < 001_init.sql
```
