import math
import os
from datetime import datetime, timezone

from locust import HttpUser, constant_throughput, task


requests_per_user = float(os.getenv("LOCUST_REQUESTS_PER_USER", "1"))
anomaly_every = int(os.getenv("LOCUST_ANOMALY_EVERY", "0"))
ingress_host = os.getenv("LOCUST_INGRESS_HOST", "stream.local")


class StreamServiceUser(HttpUser):
    """One /analyze request per iteration at a configurable per-user rate."""

    wait_time = constant_throughput(requests_per_user)

    def on_start(self):
        self.sequence = 0

    @task
    def analyze(self):
        phase = 2 * math.pi * (self.sequence % 50) / 50
        self.sequence += 1
        injected_anomaly = anomaly_every > 0 and self.sequence % anomaly_every == 0
        self.client.post(
            "/analyze",
            json={
                "timestamp": datetime.now(timezone.utc).isoformat(),
                "cpu": 50 + 6 * math.sin(phase) + (30 if injected_anomaly else 0),
                "rps": 100 + 8 * math.sin(phase) + (50 if injected_anomaly else 0),
            },
            headers={"Host": ingress_host},
            name="POST /analyze",
        )
