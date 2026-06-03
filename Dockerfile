FROM gcr.io/distroless/static-debian12
COPY radarr /usr/local/bin/radarr
ENTRYPOINT ["/usr/local/bin/radarr"]
