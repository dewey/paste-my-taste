# Build on the runner's native platform and cross-compile, so multi-arch
# builds don't need emulation.
FROM --platform=$BUILDPLATFORM golang:1.27 AS build
ARG TARGETOS TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /paste-my-taste .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /paste-my-taste /paste-my-taste
EXPOSE 8080
ENTRYPOINT ["/paste-my-taste"]
