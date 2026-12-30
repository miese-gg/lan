# Built from the main folder of the repository, because the version comes from Git: docker compose build
FROM alpine:3.25 AS version
RUN apk add --no-cache git
COPY .git /src/.git
COPY scripts /src/scripts
RUN /src/scripts/version.sh --committed >/version

FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY hub/go.mod hub/go.sum ./
RUN go mod download
COPY hub .
COPY --from=version /version /version
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(cat /version)" -o /hub .

# The hub needs nothing but its own file: no shell, no other programs.
FROM scratch
COPY --from=build /hub /usr/local/bin/hub
ENV MIESE_DATA_DIR=/data
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/hub"]
CMD ["serve"]
