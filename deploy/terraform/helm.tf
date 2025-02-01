# ─── Namespaces ───────────────────────────────────────────────────────────────

resource "kubernetes_namespace" "istio_system" {
  metadata {
    name = "istio-system"
  }

  depends_on = [module.eks]
}

resource "kubernetes_namespace" "audit" {
  metadata {
    name = "audit"
    labels = {
      # Istio auto-injects sidecar proxies into pods in this namespace.
      "istio-injection" = "enabled"
    }
  }

  depends_on = [helm_release.istiod]
}

# ─── Istio ────────────────────────────────────────────────────────────────────

resource "helm_release" "istio_base" {
  name       = "istio-base"
  repository = "https://istio-release.storage.googleapis.com/charts"
  chart      = "base"
  version    = var.istio_version
  namespace  = kubernetes_namespace.istio_system.metadata[0].name

  set {
    name  = "defaultRevision"
    value = "default"
  }
}

resource "helm_release" "istiod" {
  name       = "istiod"
  repository = "https://istio-release.storage.googleapis.com/charts"
  chart      = "istiod"
  version    = var.istio_version
  namespace  = kubernetes_namespace.istio_system.metadata[0].name

  depends_on = [helm_release.istio_base]
}

resource "helm_release" "istio_ingress" {
  name       = "istio-ingressgateway"
  repository = "https://istio-release.storage.googleapis.com/charts"
  chart      = "gateway"
  version    = var.istio_version
  namespace  = kubernetes_namespace.istio_system.metadata[0].name

  set {
    name  = "service.type"
    value = "LoadBalancer"
  }

  depends_on = [helm_release.istiod]
}

# ─── App secrets ─────────────────────────────────────────────────────────────
# In production, use AWS Secrets Manager + External Secrets Operator instead.

resource "kubernetes_secret" "db_credentials" {
  metadata {
    name      = "db-credentials"
    namespace = kubernetes_namespace.audit.metadata[0].name
  }

  data = {
    DB_HOST     = aws_db_instance.postgres.address
    DB_PORT     = tostring(aws_db_instance.postgres.port)
    DB_NAME     = var.db_name
    DB_USER     = var.db_username
    DB_PASSWORD = var.db_password
  }
}

# ─── Ingestor ─────────────────────────────────────────────────────────────────

resource "helm_release" "ingestor" {
  name      = "ingestor"
  chart     = "${path.module}/../../deploy/helm/ingestor"
  namespace = kubernetes_namespace.audit.metadata[0].name

  values = [
    yamlencode({
      image = {
        registry   = var.ecr_registry
        repository = "ingestor"
        tag        = var.app_image_tag
      }
      env = {
        DB_HOST              = aws_db_instance.postgres.address
        DB_PORT              = tostring(aws_db_instance.postgres.port)
        DB_NAME              = var.db_name
        DB_USER              = var.db_username
        DB_PASSWORD          = var.db_password
        DB_SSLMODE           = "require"
        KAFKA_BROKERS        = local.kafka_brokers
        KAFKA_TOPIC_AUDIT    = "audit.events.v1"
        KAFKA_TOPIC_DLQ      = "audit.events.dlq.v1"
        KAFKA_CONSUMER_GROUP = "audit-ingestor-v1"
        INGESTOR_GRPC_ADDR   = ":9090"
        HEALTHZ_ADDR         = ":9091"
        ENV                  = var.environment
        LOG_LEVEL            = "info"
      }
    })
  ]

  depends_on = [kubernetes_namespace.audit, helm_release.istiod]
}

# ─── Query API ────────────────────────────────────────────────────────────────

resource "helm_release" "query_api" {
  name      = "query-api"
  chart     = "${path.module}/../../deploy/helm/query-api"
  namespace = kubernetes_namespace.audit.metadata[0].name

  values = [
    yamlencode({
      image = {
        registry   = var.ecr_registry
        repository = "query-api"
        tag        = var.app_image_tag
      }
      env = {
        DB_HOST     = aws_db_instance.postgres.address
        DB_PORT     = tostring(aws_db_instance.postgres.port)
        DB_NAME     = var.db_name
        DB_USER     = var.db_username
        DB_PASSWORD = var.db_password
        DB_SSLMODE  = "require"
        HTTP_ADDR   = ":8080"
        API_KEY_MAP = var.query_api_key_map
        ENV         = var.environment
        LOG_LEVEL   = "info"
      }
      istio = {
        enabled = true
        gateway = "istio-system/audit-gateway"
        host    = "*"
      }
    })
  ]

  depends_on = [kubernetes_namespace.audit, helm_release.istiod]
}

# ─── Producer ─────────────────────────────────────────────────────────────────

resource "helm_release" "producer" {
  name      = "producer"
  chart     = "${path.module}/../../deploy/helm/producer"
  namespace = kubernetes_namespace.audit.metadata[0].name

  values = [
    yamlencode({
      image = {
        registry   = var.ecr_registry
        repository = "producer"
        tag        = var.app_image_tag
      }
      env = {
        INGESTOR_GRPC_ADDR = "ingestor.audit.svc.cluster.local:9090"
        KAFKA_BROKERS      = local.kafka_brokers
        KAFKA_TOPIC_AUDIT  = "audit.events.v1"
        TENANT_ID          = "tnt_prod"
        SERVICE_NAME       = "producer"
        MODE               = "both"
        RATE_PER_SEC       = "2"
        ENV                = var.environment
        LOG_LEVEL          = "info"
      }
    })
  ]

  depends_on = [kubernetes_namespace.audit, helm_release.ingestor]
}
