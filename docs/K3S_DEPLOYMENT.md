# Kiến trúc triển khai `pes-multiuser` (1 Cluster 1 Node, 3 Môi trường: dev, staging, prod)

Tài liệu cập nhật kiến trúc `pes-multiuser` chạy trên **1 cluster K3s 1 node duy nhất** (tối ưu bộ nhớ, không ràng buộc cố định local hay cloud), phân tách môi trường theo **Namespace**, quản lý GitOps qua **Argo CD**, tách rời tệp `values` cho monitoring theo mô hình multi-source, không dùng sidecar hay service mesh nặng, và hỗ trợ bật/tắt linh hoạt theo nhu cầu.

---

## 1. Tổng quan kiến trúc

* **Cluster:** 1 cluster K3s, 1 node duy nhất (dùng `local-path` cho PVC SQLite và Traefik Ingress mặc định; khi triển khai lên cloud có thể đổi `StorageClass` / `IngressClass` cho khớp provider).
* **Cô lập môi trường:** 3 namespace riêng:
  * `pes-dev`
  * `pes-staging`
  * `pes-prod`
* **Giám sát (Observability):** Tách ở namespace `monitoring`, không sidecar, không Istio Ambient mesh, không tracing SDK ở giai đoạn đầu.
* **Lối vào:** Nội bộ qua Ingress/hosts (`pes-dev.home.arpa`, `pes-staging.home.arpa`, `pes-multi.home.arpa`) hoặc `kubectl port-forward`; khi chạy trên cloud thì gắn domain + TLS và khóa cổng UI/metrics.
* **GitOps (Argo CD):** Tách `AppProject` (`pes`, `monitoring`) và các `Application` theo môi trường + monitoring. Tắt `selfHeal` / `auto-sync` để chủ động kiểm soát và scale khi cần tiết kiệm RAM.

---

## 2. Phân tách môi trường (`dev`, `staging`, `prod`)

| Tiêu chí | `dev` (`pes-dev`) | `staging` (`pes-staging`) | `prod` (`pes-prod`) |
| :--- | :--- | :--- | :--- |
| **Mục đích** | Code, test nhanh tính năng mới | Kiểm thử tích hợp, QA, E2E / performance | Bản ổn định phục vụ chính |
| **Trạng thái mặc định** | Có thể bật khi dev | Mặc định scale về `0`, chỉ bật khi test | Bật khi dùng/demo (hoặc tắt khi dồn tài nguyên) |
| **Replicas gợi ý** | `1` (`web.replicaCount`, `backend.replicaCount`) | `0` mặc định, `1` khi test | `1` (hoặc `0` khi tạm nghỉ) |
| **Storage (SQLite / PVC)** | PVC riêng (`persistence.*`), dễ reset | PVC riêng, seed dữ liệu test | PVC riêng (`local-path` / RWO), backup trước nâng cấp |
| **Log & bảo mật** | `LOG_LEVEL=debug` | `LOG_LEVEL=info`, kiểm tra cấu hình | `LOG_LEVEL=warn`, tách/chặn `/metrics` khỏi lối vào ngoài |
| **Argo CD sync** | Manual sync (tắt auto-sync) | Manual sync (tắt auto-sync) | Manual sync (tắt auto-sync), review diff trước khi sync |

---

## 3. Thành phần trong từng môi trường

Mỗi namespace (`pes-dev`, `pes-staging`, `pes-prod`) gồm:

* **Web (Caddy):** Serve SPA, reverse proxy tới Go backend, log ra `stdout`/`stderr`.
* **Backend (Go):** Phục vụ API, giữ tối đa `1` replica khi dùng SQLite để tránh tranh ghi file, log ra `stdout`/`stderr`.
* **Storage (`backend-pvc.yaml`):** PVC riêng theo namespace (`ReadWriteOnce`), mount `/data`.
* **Service & Ingress (`ingress.yaml`):** Trỏ về service web qua `traefik`.
* **Values đồng bộ:** `deploy/k8s/argocd/values/pes-<env>.yaml` bám đúng schema `values.yaml` gốc (`backend.replicaCount`, `backend.image.*`, `persistence.*`, `web.*`, `ingress.*`).

---

## 4. Kiến trúc Observability (Namespace `monitoring`)

* **Metrics hạ tầng:** Dùng `metrics-server` sẵn có của K3s (`kubectl top nodes` / `kubectl top pods`).
* **Metrics & Dashboard (`monitoring-metrics`):** Multi-source Argo CD kết hợp Git `ref: values` và `kube-prometheus-stack`, đọc `deploy/k8s/argocd/values/monitoring-metrics.yaml` (tắt `alertmanager` và các scraper control-plane K3s mặc định như `kubeEtcd`, `kubeControllerManager`, `kubeScheduler`, `kubeProxy`; giới hạn retention & RAM).
* **Logs (`monitoring-logs`):** Multi-source Argo CD kết hợp Git `ref: values`, **Loki** (`SingleBinary`, `replicas: 1`, tắt `backend`/`read`/`write` và caches) qua `monitoring-logs-loki.yaml`, và **Grafana Alloy** (`DaemonSet` đọc `/var/log/pods/*/*/*.log`) qua `monitoring-logs-alloy.yaml`.
* **Quy tắc dữ liệu:** Không đưa `user_id`, `file_id`, token hay metadata bản rõ vào label metric/log.

---

## 5. Ước lượng bộ nhớ (RAM) & ngân sách vận hành

Ước lượng theo `values` tối ưu (chưa gồm OS host/VM):

| Khối | Requests ước lượng | Limits / Burst thực tế | Ghi chú |
| :--- | :--- | :--- | :--- |
| **K3s control plane + Traefik + CoreDNS** | \~0.6–1.0 GB | \~1.2–1.8 GB | Nền 1 node |
| **Argo CD** | \~0.6–1.0 GB | \~1.2–2.0 GB | Spike khi diff/sync nhiều app |
| **`monitoring-metrics`** (Prometheus + Grafana) | \~0.4–0.6 GB | \~1.0–1.6 GB | Tắt Alertmanager, retention 2d |
| **`monitoring-logs`** (Loki SingleBinary + Alloy) | \~0.2–0.3 GB | \~0.6–1.0 GB | Alloy nhẹ, Loki burst khi index log |
| **`pes-dev`** (Go + Caddy) | \~0.1 GB | \~0.3–0.4 GB | `backend` 256Mi, `web` 128Mi |
| **`pes-prod`** (Go + Caddy) | \~0.15–0.2 GB | \~0.4–0.6 GB | `backend` 384Mi, `web` 192Mi |
| **`pes-staging`** | `0` | `0` (bật \~0.3–0.4 GB) | Mặc định tắt |

* **Tổng khi bật full 3 env + monitoring + Argo CD:** \~3.5–5.5 GB (burst dễ chạm >5.5–7 GB).
* **Chế độ tiết kiệm (1 env + tắt monitoring):** \~1.8–3.0 GB.
* **Chế độ debug (1 env + logs hoặc metrics):** \~2.8–4.5 GB.
* **Gợi ý hạ tầng:** Node tối thiểu **8 GB RAM** nếu bật luân phiên/tắt bớt khối; **16 GB RAM** nếu muốn giữ đồng thời nhiều môi trường + observability.

---

## 6. Thứ tự triển khai khuyến nghị

1. **Bootstrap trên host:** Tạo namespace (`pes-dev`, `pes-staging`, `pes-prod`, `monitoring` nếu chưa có), apply `argocd/projects/` rồi `argocd/apps/`.
2. **Dựng 1 môi trường nền:** Sync `pes-dev` hoặc `pes-prod`, xác nhận PVC `local-path`, Ingress `traefik` và truy cập từ host.
3. **Bật monitoring theo từng lớp:** Sync `monitoring-logs` trước, xác nhận log `pes-*` vào Loki; sync `monitoring-metrics` khi cần dashboard.
4. **Mở rộng đủ 3 env:** Sync các `Application` còn lại qua Argo CD.
5. **Hạng mục sau:** Gắn `/metrics` cho Go backend/Caddy + `ServiceMonitor`/`PodMonitor`; cân nhắc tracing khi có nhu cầu thực tế.

---

## 7. Vận hành bật / tắt theo môi trường (tiết kiệm RAM)

```bash
# Tắt tạm 1 môi trường (chỉ khi Argo CD tắt auto-sync / selfHeal)
kubectl scale deploy,statefulset --all -n pes-staging --replicas=0

# Bật lại 1 môi trường
kubectl scale deploy,statefulset --all -n pes-staging --replicas=1

# Tắt / bật bộ giám sát khi không debug
kubectl scale deploy,statefulset --all -n monitoring --replicas=0
kubectl scale deploy,statefulset --all -n monitoring --replicas=1

# Kiểm tra nhanh
kubectl get pods -n pes-dev -n pes-staging -n pes-prod -n monitoring
kubectl top nodes
kubectl top pods -A --sort-by=memory | head -n 20
```

---

## 8. Cấu trúc dự kiến

```text
pes-multiuser/
├── .github/
│   ├── actions/
│   │   ├── gitleaks-scan/
│   │   ├── backend-go-test/
│   │   ├── frontend-ts-test/
│   │   └── docker-image-build/
│   └── workflows/
│       └── ci.yml                               # Scan, test, build & push image lên ghcr.io
├── backend/
│   ├── Dockerfile
│   └── ...
├── frontend/
│   └── ...
├── docs/
│   └── K3S_GITOPS_DEPLOYMENT.md
└── deploy/
    ├── caddy/
    │   ├── Dockerfile
    │   └── Caddyfile
    └── k8s/
        ├── chart/
        │   ├── Chart.yaml
        │   ├── values.yaml                      # global, backend.*, persistence.*, web.*, caddyConfig.*, ingress.*
        │   └── templates/
        │       ├── _helpers.tpl
        │       ├── backend-deployment.yaml
        │       ├── backend-service.yaml
        │       ├── backend-pvc.yaml
        │       ├── web-deployment.yaml
        │       ├── web-service.yaml
        │       ├── ingress.yaml
        │       └── configmap-caddy.yaml
        ├── argocd/
        │   ├── projects/
        │   │   ├── project-pes.yaml             # pes-dev, pes-staging, pes-prod
        │   │   └── project-monitoring.yaml      # monitoring (prometheus, grafana, loki/alloy)
        │   ├── apps/
        │   │   ├── app-dev.yaml
        │   │   ├── app-staging.yaml
        │   │   ├── app-prod.yaml
        │   │   ├── app-monitoring-metrics.yaml  # multi-source + $values
        │   │   └── app-monitoring-logs.yaml     # multi-source + $values
        │   └── values/
        │       ├── pes-dev.yaml
        │       ├── pes-staging.yaml
        │       ├── pes-prod.yaml
        │       ├── monitoring-metrics.yaml
        │       ├── monitoring-logs-loki.yaml
        │       └── monitoring-logs-alloy.yaml
        └── scripts/
            ├── bootstrap.sh
            └── ops.sh
```

---

## 9. Ranh giới script & CI/CD

* **`bootstrap.sh` (chạy 1 lần trên host có `kubectl` trỏ K3s):** Tạo namespace cần thiết, apply `argocd/projects/` rồi `argocd/apps/`.
* **`ops.sh up|down <dev|staging|prod|monitoring>`:** Bọc `kubectl scale` (0/1) + `kubectl top nodes` để giải phóng RAM nhanh; chỉ an toàn khi Argo CD không bật `selfHeal`.
* **Pipeline CI/CD:** Build & push image `pes-multiuser` (backend/web), cập nhật tag/values tương ứng trong `deploy/k8s/argocd/values/pes-<env>.yaml` trên Git; không `kubectl apply` đè trực tiếp lên cluster.
