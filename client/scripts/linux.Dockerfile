# Builds the Linux client. Started by scripts/release.sh, which copies the result out of it.
FROM node:24-bookworm-slim AS interface
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci
COPY . .
RUN npm run build

# The client runs on systems that are at least as new as this one.
FROM ubuntu:22.04 AS app
RUN apt-get update && apt-get install -y --no-install-recommends \
    build-essential ca-certificates curl libwebkit2gtk-4.1-dev libdbus-1-dev pkg-config
RUN curl --proto '=https' -sSf https://sh.rustup.rs | sh -s -- -y --profile minimal --default-toolchain 1.101.0
ENV PATH="/root/.cargo/bin:$PATH"
WORKDIR /app
COPY package.json ./
COPY src-tauri src-tauri
COPY --from=interface /app/dist dist
# The feature makes the client use the interface built above instead of a development server.
ARG VERSION
RUN cd src-tauri && TAURI_CONFIG="{\"version\":\"$VERSION\"}" cargo build --release --locked --features tauri/custom-protocol

FROM scratch
COPY --from=app /app/src-tauri/target/release/miesegg /miesegg
