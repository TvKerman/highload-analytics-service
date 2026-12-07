"""Deterministic-rate IoT load generator for the highload service."""

from __future__ import annotations

import math
import os
import random
import time

from locust import HttpUser, LoadTestShape, constant_pacing, task

TARGET_RPS = int(os.getenv("LOAD_TARGET_RPS", "1000"))
DURATION_SECONDS = int(os.getenv("LOAD_DURATION_SECONDS", "300"))
ANOMALY_RATE = float(os.getenv("LOAD_ANOMALY_RATE", "0.02"))


class MetricUser(HttpUser):
    wait_time = constant_pacing(1.0)

    @task
    def send_metric(self) -> None:
        now = time.time()
        injected = random.random() < ANOMALY_RATE
        rps = TARGET_RPS + 40 * math.sin(now / 30) + random.gauss(0, 15)
        if injected:
            rps *= random.uniform(3.5, 5.5)
        cpu = min(100.0, max(0.0, 45 + rps / 50 + random.gauss(0, 2)))
        payload = {
            "timestamp": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
            "cpu": round(cpu, 3),
            "rps": round(max(0.0, rps), 3),
        }
        with self.client.post(
            "/api/v1/metrics",
            json=payload,
            name="/api/v1/metrics",
            catch_response=True,
        ) as response:
            if response.status_code != 202:
                response.failure(f"Expected 202, got {response.status_code}: {response.text[:200]}")
            else:
                response.success()


class FiveMinuteConstantRpsShape(LoadTestShape):
    def tick(self):
        elapsed = self.get_run_time()
        if elapsed >= DURATION_SECONDS:
            return None
        return TARGET_RPS, min(200, TARGET_RPS)
