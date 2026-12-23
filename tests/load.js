import http from "k6/http";
import { check } from "k6";

const base = __ENV.BASE_URL || "http://localhost:8080";
const access = __ENV.ACCESS_TOKEN;

export const options = {
  vus: Number(__ENV.VUS || 5),
  duration: __ENV.DURATION || "15s",
  thresholds: { http_req_failed: ["rate<0.01"] },
};

export default function () {
  const response = access
    ? http.get(base + "/api/v1/tasks?limit=20", {
        headers: { Authorization: "Bearer " + access },
      })
    : http.get(base + "/health");
  check(response, { "status is 200": (result) => result.status === 200 });
}
