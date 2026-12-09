FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server && mkdir -p /out/uploads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/server /server
# Owned by the distroless nonroot user so the uploads volume is writable
COPY --from=build --chown=65532:65532 /out/uploads /data/uploads
EXPOSE 8080
ENTRYPOINT ["/server"]
