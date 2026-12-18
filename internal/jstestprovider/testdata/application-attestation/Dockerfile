FROM scratch
COPY fixture-server /fixture-server
USER 65532:65532
HEALTHCHECK --interval=250ms --timeout=1s --retries=20 CMD ["/fixture-server", "healthcheck"]
ENTRYPOINT ["/fixture-server"]
