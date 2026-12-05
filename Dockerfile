# Built by tools/dist/image.sh from the Linux binaries that tools/dist/build.sh
# stages in dist/stage; .dockerignore leaves everything else out of the context.

# scratch cannot make a directory, so the store's is made here and copied
# over, owned by the user the server runs as.
FROM --platform=$BUILDPLATFORM alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf AS data
RUN mkdir /data

FROM scratch
ARG TARGETARCH
LABEL org.opencontainers.image.title="nsop" \
    org.opencontainers.image.description="Runs Go benchmarks, keeps their results and profiles, and serves a site over them" \
    org.opencontainers.image.licenses="MIT" \
    org.opencontainers.image.source="https://github.com/lynxbase/nsop"
COPY --from=data --chown=65532:65532 /data /data
# The mode is set here: an artifact store between the build and this file does
# not keep it.
COPY --chmod=0755 dist/stage/linux-${TARGETARCH}/nsop /usr/local/bin/nsop
USER 65532:65532
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/nsop"]
CMD ["serve", "--data", "/data"]
