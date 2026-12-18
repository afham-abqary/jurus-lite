# Build stage: compile one static binary
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /jurus .

# Final stage: no shell, no package manager and not root
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /jurus /jurus
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s CMD ["/jurus", "-healthcheck"]
ENTRYPOINT ["/jurus"]