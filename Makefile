NETWORK_NAME ?= loop-network

IMAGE_NAME ?= go-server
CONTAINER_NAME ?= go-server
PORT ?= 8080

POSTGRES_PORT ?= 5432
POSTGRES_PASSWORD ?= root
POSTGRES_CONTAINER ?= go-postgres

# if this func exists we ensure that it will run the make function we have created
.PHONY: image container start run db-run seed

seed:
	docker compose exec backend go run ./cmd/seed

network:
	docker network inspect "$(NETWORK_NAME)" >/dev/null 2>&1 || \
		docker network create "$(NETWORK_NAME)"


#-------------------------Backend-----------------------#
image:
	docker build --target development -t "$(IMAGE_NAME)" .


# -v  mounts a directory from your computer into the container.
# container: image
# 	docker create \
# 		--env-file "$(CURDIR)/.env" \
# 		-p "$(PORT):$(PORT)" \
# 		-v "$(CURDIR):/app" \
# 		--name "$(CONTAINER_NAME)" \
# 		"$(IMAGE_NAME)"


run: image db-run
	docker run --rm \
		--network "$(NETWORK_NAME)" \
		--env-file "$(CURDIR)/.env" \
		-p "$(PORT):$(PORT)" \
		-v "$(CURDIR):/app" \
		--name "$(CONTAINER_NAME)" \
		"$(IMAGE_NAME)"


#-------------------------Backend-----------------------#


#-------------------------Db----------------------------#
# TODO starts PostgreSQL with --rm and no named persistent volume. The running database uses an anonymous volume, which Docker removes when that container exits.
db-run: network
	docker run --rm \
		--name "$(POSTGRES_CONTAINER)" \
		--network "$(NETWORK_NAME)" \
		--volume loop-postgres-data:/var/lib/postgresql \
		-p "$(POSTGRES_PORT):$(POSTGRES_PORT)" \
		-e POSTGRES_PASSWORD="$(POSTGRES_PASSWORD)" \
		-d postgres 

# -d detatch instance
# -e env varable

#-------------------------Db---------------------------#
