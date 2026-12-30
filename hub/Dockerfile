FROM golang:1.27.5-alpine3.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=0.0.0-dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o /hub .

# The hub needs nothing but its own file: no shell, no other programs.
FROM scratch
COPY --from=build /hub /usr/local/bin/hub
ENV MIESE_DATA_DIR=/data
USER 1000:1000
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/hub"]
CMD ["serve"]
