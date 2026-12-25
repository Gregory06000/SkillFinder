# Construction : l'exécutable contient toute l'application, interface comprise.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY . .
ARG TARGETOS TARGETARCH VERSION=dev
# timetzdata : fuseaux horaires inclus, pour que la variable TZ soit respectée.
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -tags timetzdata -ldflags "-s -w -X main.version=$VERSION" -o /out/vigifuite . \
    && mkdir /out/data

# Image finale : ni système, ni interpréteur de commandes, ni droits particuliers.
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/vigifuite /
COPY --from=build --chown=65532:65532 /out/data /data
USER 65532:65532
# 0.0.0.0 vaut dans le conteneur : c'est le port publié qui décide de l'accès.
ENV VIGIFUITE_DATA=/data VIGIFUITE_HOST=0.0.0.0 VIGIFUITE_MANAGED=1
EXPOSE 8787
VOLUME /data
HEALTHCHECK --interval=1m --timeout=6s --start-period=15s CMD ["/vigifuite", "healthcheck"]
ENTRYPOINT ["/vigifuite"]
