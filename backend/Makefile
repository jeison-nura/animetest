DOMAIN ?= mnglib.localhost

.PHONY: up down logs tidy build gateway-auth smoke

up:
	docker compose -f deploy/docker-compose.yml up --build -d

down:
	docker compose -f deploy/docker-compose.yml down

logs:
	docker compose -f deploy/docker-compose.yml logs -f

tidy:
	cd gateway && go mod tidy
	cd services/auth && go mod tidy
	cd services/content && go mod tidy
	cd services/activity && go mod tidy

build: tidy
	cd gateway && go build ./...
	cd services/auth && go build ./...
	cd services/content && go build ./...
	cd services/activity && go build ./...

# smoke trusts Caddy's local CA for its own calls only (*.localhost setups).
smoke:
	docker compose -f deploy/docker-compose.yml cp edge:/data/caddy/pki/authorities/local/root.crt deploy/caddy-root.crt
	@echo "== health =="
	curl -s --cacert deploy/caddy-root.crt --ssl-revoke-best-effort https://api.$(DOMAIN)/healthz
	@echo
	@echo "== register =="
	curl -s --cacert deploy/caddy-root.crt --ssl-revoke-best-effort -X POST https://api.$(DOMAIN)/auth/register \
		-H "Content-Type: application/json" \
		-d '{"email":"senpai@mnglib.io","username":"AnimeSenpai","password":"secret123"}'
	@echo
	@echo "== login =="
	curl -s --cacert deploy/caddy-root.crt --ssl-revoke-best-effort -X POST https://api.$(DOMAIN)/auth/login \
		-H "Content-Type: application/json" \
		-d '{"email":"senpai@mnglib.io","password":"secret123"}'
	@echo
