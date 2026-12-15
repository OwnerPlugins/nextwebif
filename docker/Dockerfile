# External remux/transcode service for NextWebif (Stream-Modus „Extern“).
# Build from the project root:  docker build -f docker/Dockerfile -t nextwebif-remux .
FROM golang:1.24-alpine AS build
WORKDIR /src
COPY server/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /nextwebif .

FROM alpine:3.21
RUN apk add --no-cache ffmpeg
COPY --from=build /nextwebif /usr/local/bin/nextwebif
EXPOSE 8787
ENTRYPOINT ["nextwebif", "-remux", "-listen", ":8787"]
