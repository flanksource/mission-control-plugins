ARG GO_VERSION=1.27.5
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION}-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e AS builder

ARG PLUGIN=kubernetes-metrics
ARG VERSION=dev
ARG BUILD_DATE
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG TASK_VERSION=v3.47.0

WORKDIR /src
RUN go install github.com/go-task/task/v3/cmd/task@${TASK_VERSION}
COPY Taskfile.yml ./
COPY ${PLUGIN}/ ./${PLUGIN}/
RUN MISSION_CONTROL_PLUGIN_PATH=/out \
  task build:plugin:ci PLUGIN=${PLUGIN} VERSION=${VERSION} BUILD_DATE="${BUILD_DATE}" TARGET_GOOS=${TARGETOS} TARGET_GOARCH=${TARGETARCH}

FROM gcr.io/distroless/static-debian12:nonroot@sha256:d093aa3e30dbadd3efe1310db061a14da60299baff8450a17fe0ccc514a16639
ARG PLUGIN=kubernetes-metrics
COPY --from=builder /out/${PLUGIN} /usr/local/bin/${PLUGIN}
EXPOSE 9000
ENTRYPOINT ["/usr/local/bin/kubernetes-metrics"]
CMD ["--serve", ":9000"]
