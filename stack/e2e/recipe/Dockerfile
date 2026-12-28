# Extension for local manual-approval recipes only. See docs/runner-020.md.
ARG RUNNER_BASE
FROM ${RUNNER_BASE}
USER root
COPY --chmod=0555 kubectl /usr/local/bin/kubectl
RUN apt-get update && apt-get install -y --no-install-recommends python3 ca-certificates && \
    rm -rf /var/lib/apt/lists/*
USER 10001:10001
RUN python3 -I -c 'import sqlite3, sys; assert sys.version_info >= (3, 11)' && \
    git --version && kubectl version --client=true && test -x /usr/local/bin/iacstack
