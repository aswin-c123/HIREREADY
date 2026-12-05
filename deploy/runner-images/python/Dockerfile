# Sandbox image for running untrusted Python solutions.
# No network, read-only root, non-root user: enforced by the runner's docker run flags.
FROM python:3.12-slim
RUN useradd --uid 1000 --no-create-home --shell /usr/sbin/nologin runner
COPY harness.py /opt/harness/harness.py
USER 1000:1000
WORKDIR /tmp
ENTRYPOINT ["python", "-I", "-B", "/opt/harness/harness.py"]
